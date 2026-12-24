import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { finalize } from 'rxjs';
import { ActionButton } from '../../../templates/action-button/action-button';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { LeasingService } from '../../../api/generated/client';
import { GetPartyParams } from '../../../api/generated/zod/leasing/leasing.zod';
import { checkedPathParam } from '../../../core/path-param';
import { NewParty, newPartyPhonesMax } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { CurrentUser } from '../../../core/current-user';
import { fillOncePerRecord } from '../../../core/fill-once-per-record';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { RowList } from '../../../core/row-list';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { viewStateFor, ViewState } from '../../../core/view-state';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { RepeatableRows } from '../../../templates/repeatable-rows/repeatable-rows';

const invalidAddress = { title: '找不到此客戶', description: '網址中的客戶識別碼不正確。' };
const labels = { category: '類別', name: '名稱', phones: '電話' };
const recoveryText = '客戶可能已新增。請以相同內容重新送出，或回到清單確認。';
function deletion(name: string) {
  return {
    question: `確定要刪除 ${name} 嗎？`,
    consequence: '刪除後將從客戶清單移除。',
    verb: '刪除',
    success: '已刪除客戶',
  } as const;
}

@Component({
  selector: 'app-party-form-page',
  imports: [
    ReactiveFormsModule,
    ActionButton,
    NzFormModule,
    NzInputModule,
    NzModalModule,
    NzRadioModule,
    FormFields,
    FormPage,
    PageBody,
    PageFrame,
    RepeatableRows,
  ],
  providers: [ConfirmDialog],
  templateUrl: './party-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartyFormPage {
  protected readonly pageNames = pageNames;
  protected readonly labels = labels;
  protected readonly max = newPartyPhonesMax;
  protected readonly serverErrors = serverErrors;
  private readonly api = inject(LeasingService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly user = inject(CurrentUser);
  private readonly dialog = inject(ConfirmDialog);
  private readonly param = checkedPathParam('id', GetPartyParams.shape.id);
  protected readonly isNew = computed(() => this.param().status === 'absent');
  private readonly forbidden = this.route.snapshot.data['forbidden'] === true;
  private readonly id = computed(() => {
    const param = this.param();
    return param.status === 'valid' ? param.value : undefined;
  });
  private readonly party = rxResource({
    params: () => (this.forbidden ? undefined : this.id()),
    stream: ({ params }) => this.api.getParty(params),
  });
  protected readonly state = computed<ViewState>(() =>
    this.forbidden
      ? { kind: 'forbidden' }
      : viewStateFor({
          invalidAddress: this.param().status === 'invalid' ? invalidAddress : undefined,
          resources: [this.party],
        }),
  );
  private readonly actions = computed(() =>
    this.party.hasValue() ? this.party.value().allowedActions : [],
  );
  protected readonly canSave = computed(() =>
    this.isNew()
      ? this.user.can('leasing.party.create')
      : this.actions().includes('leasing.party.update'),
  );
  protected readonly deleting = signal(false);
  protected readonly reason = computed(() => {
    if (!this.party.hasValue()) return undefined;
    const item: {
      allowedActions: string[];
      blockedActions?: { action: string; reason: string }[];
    } = this.party.value();
    return item.blockedActions?.find((entry) => entry.action === 'leasing.party.delete')?.reason;
  });
  protected readonly canDelete = computed(
    () => this.actions().includes('leasing.party.delete') && !this.submission.outcomeUnknown(),
  );

  protected readonly phones = new RowList(() => new FormControl('', { nonNullable: true }), true);
  protected readonly form = new FormGroup({
    category: new FormControl<NewParty['category']>('person', { nonNullable: true }),
    name: new FormControl('', { nonNullable: true }),
    phones: this.phones,
  });
  private readonly rows = viewChild(RepeatableRows);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly checks = contractChecks(
    NewParty,
    this.form.controls,
    labels,
    (name, index) => {
      if (index !== undefined) this.rows()?.focus(index);
      else this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus();
    },
  );
  private readonly creation = new IdempotentSubmission((details: NewParty, key: string) =>
    this.api.createParty(details, { 'Idempotency-Key': key }),
  );
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: computed(() => this.canSave() && !this.deleting()),
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  protected readonly busy = computed(() => this.deleting() || this.submission.saving());
  protected readonly formState = {
    saving: this.busy,
    formErrors: this.submission.formErrors,
    outcomeUnknown: this.submission.outcomeUnknown,
    resend: this.submission.resend.bind(this.submission),
  };
  protected readonly recovery = { description: recoveryText, saved: () => this.saved() };

  constructor() {
    this.phones.push(this.phones.createRow());
    fillOncePerRecord(this.id, this.party, ({ name, category, phones }) => {
      this.checks.reset();
      this.phones.clear();
      for (const number of phones.length ? phones : ['']) {
        this.phones.push(new FormControl(number, { nonNullable: true }));
      }
      this.form.reset({ name, category, phones: this.phones.getRawValue() });
      setEditable(this.form, this.canSave() && !this.busy() && !this.submission.outcomeUnknown());
    });
  }

  protected save() {
    if (this.deleting()) return;
    this.checks.save(() =>
      this.submission.send(
        () => {
          const details = { ...this.form.getRawValue(), phones: this.phones.requestValues() };
          const id = this.id();
          return id === undefined
            ? this.creation.submit(details)
            : this.api.updateParty(id, details);
        },
        () => this.saved(),
      ),
    );
  }

  protected confirmDelete() {
    if (!this.canDelete() || this.reason() || !this.party.hasValue() || this.busy()) return;
    const { name, id } = this.party.value();
    this.dialog.open({
      ...deletion(name),
      destructive: true,
      request: () => {
        this.deleting.set(true);
        setEditable(this.form, false);
        return this.api.deleteParty(id).pipe(finalize(() => this.deleting.set(false)));
      },
      done: () => this.back(),
    });
  }

  private saved() {
    this.message.success(savedMessage);
    this.back();
  }

  private back() {
    void this.router.navigate(['/parties'], { queryParamsHandling: 'preserve' });
  }
}
