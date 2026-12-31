import {
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  linkedSignal,
  signal,
  untracked,
} from '@angular/core';
import { FormGroup } from '@angular/forms';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { from, filter } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';
import { FormFields } from '../../../templates/form-page/form-page-frame';
import { PanelForm } from '../../../templates/panel-form/panel-form';
import { PanelSubmission } from '../../../templates/panel-form/panel-submission';
import type {
  CreateReceipts201,
  CreateReceiptsBody,
  LeaseDetails,
} from '../../../api/generated/client/model';
import { formatDate, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { Charge, Collection } from '../../../lease-fields/collection';
import { CollectionFields } from './collection-fields';

function collectionItems(lease: LeaseDetails): Charge[] {
  return lease.charges
    .filter((item) => item.outstandingAmount > 0)
    .sort((a, b) => {
      if (a.kind !== b.kind) return a.kind === 'deposit' ? -1 : 1;
      return (a.startDate ?? a.dueDate).localeCompare(b.startDate ?? b.dueDate);
    })
    .map((item) => ({
      id: item.id,
      item: item.kind === 'deposit' ? '押金' : cycles[lease.cycle] + '租金',
      period:
        item.kind === 'deposit'
          ? ''
          : formatDate(item.startDate) + ' 至 ' + formatDate(item.endDate),
      due: formatDate(item.dueDate),
      amount: item.amountDue,
      original: item.originalAmount,
      paid: item.receivedAmount,
      settled: item.status === 'settled',
    }));
}

const destination = {
  name: '新增收款',
  listName: pageNames.workbench,
  list: '/workbench',
} as const;

function requestBody(form: Collection): CreateReceiptsBody {
  return {
    method: form.method === '現金' ? 'cash' : 'transfer',
    receivedDate: form.date,
    items: form.selected.map((row) => ({ chargeId: row.charge.id, amount: row.amount })),
  };
}

function receiptMessage(lease: LeaseDetails, amount: number, draft?: Collection) {
  const paid = '已收 ' + lease.room.number + ' ' + lease.tenant.name + ' ' + formatMoney(amount);
  if (!draft) return paid;
  const due = draft.rows.filter((row) => row.days >= 0);
  const rent = due.filter((row) => row.charge.period).reduce((sum, row) => sum + row.remaining, 0);
  const deposit = due.find((row) => !row.charge.period)?.remaining;
  const remaining = [
    rent && '租金 ' + formatMoney(rent),
    deposit && '押金 ' + formatMoney(deposit),
  ].filter(Boolean);
  return remaining.length ? paid + '，尚有' + remaining.join('、') + ' 未收' : paid;
}

@Component({
  selector: 'app-collection-panel',
  imports: [CollectionFields, PanelForm, FormFields, NzAlertModule, NzButtonModule, NzFlexModule],
  templateUrl: './collection-panel.html',
})
export class CollectionPanel {
  readonly lease = input.required<LeaseDetails>();
  readonly filter = input.required<string>();
  readonly draft = linkedSignal<{ lease: LeaseDetails; filter: string }, Collection>({
    source: () => ({ lease: this.lease(), filter: this.filter() }),
    computation: ({ lease, filter }, previous): Collection => {
      const sameLease = previous?.source.lease.id === lease.id && previous.source.filter === filter;
      return new Collection(collectionItems(lease), sameLease ? previous.value : undefined);
    },
  });
  readonly refresh = input.required<() => Promise<boolean>>();
  protected readonly money = formatMoney;
  private readonly api = inject(LeasingService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly record = computed(() => this.lease().id);
  protected readonly failed = linkedSignal({
    source: this.record,
    computation: (): 'saved' | 'refused' | null => null,
  });
  private readonly paid = linkedSignal({
    source: this.record,
    computation: (): number | null => null,
  });
  protected readonly success = computed(() => {
    const amount = this.paid();
    if (amount === null) return '';
    const pending = this.panel.reloading() && this.panel.submission.saving();
    return receiptMessage(this.lease(), amount, pending ? undefined : this.draft());
  });
  protected readonly editable = signal(false);
  private readonly creation = new IdempotentSubmission(
    destination,
    (body: CreateReceiptsBody, key) =>
      this.api.createReceipts(this.record(), body, { 'Idempotency-Key': key }),
  );
  protected readonly panel = new PanelSubmission({
    record: this.record,
    form: new FormGroup({}),
    canSave: computed(
      () =>
        !this.failed() &&
        this.lease().charges.some(
          (c) => c.outstandingAmount > 0 && c.allowedActions.includes('leasing.receipt.create'),
        ),
    ),
    applyEditable: (editable) => this.editable.set(editable),
    idempotent: this.creation,
    saved: (result: CreateReceipts201) => {
      this.paid.set(result.receipts.reduce((sum, item) => sum + item.amount, 0));
      void this.update();
    },
    reload: () => from(this.refresh()()).pipe(filter(Boolean)),
    reloaded: () => this.resetDraft(),
  });

  // A background refresh after success or refusal only locks the fields.
  get switchGuard() {
    return this.panel.reloading() && !this.panel.submission.outcomeUnknown()
      ? undefined
      : this.panel;
  }

  constructor() {
    effect(() => {
      const submission = this.panel.submission;
      if (submission.formErrors().length && !submission.outcomeUnknown()) {
        untracked(() => void this.update(true));
      }
    });
  }

  protected save() {
    if (this.panel.reloading()) return;
    const form = this.draft();
    const invalid = form.submit();
    if (invalid) {
      this.host.nativeElement.querySelector<HTMLInputElement>('#' + invalid)?.focus();
      return;
    }
    this.panel.submission.send(() => {
      for (const row of form.selected) row.submitted = true;
      return this.creation.submit(requestBody(form));
    }, this.panel.options.saved);
  }

  protected async update(refused = false) {
    if (this.panel.reloading()) return;
    const id = this.record();
    this.panel.reloading.set(true);
    const ok = await this.refresh()();
    this.panel.reloading.set(false);
    if (id !== this.record()) return;
    this.failed.set(ok ? null : refused ? 'refused' : 'saved');
    if (ok && !refused) {
      this.resetDraft();
      this.panel.restart();
    }
  }

  private resetDraft() {
    this.draft.set(new Collection(collectionItems(this.lease())));
  }
}
