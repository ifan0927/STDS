import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  OnDestroy,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { tap } from 'rxjs';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { ActionButton } from '../../../templates/action-button/action-button';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { LeasingService } from '../../../api/generated/client';
import type { Party } from '../../../api/generated/client/model';
import { NewParty } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';

import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { PartyFields, labels } from '../../../party-fields/party-fields';
import { PartyFieldsModel } from '../../../party-fields/party-fields-model';
import { ExistingIdentity } from './existing-identity';

const recoveryText = '客戶可能已新增。請以相同內容重新送出，或回到清單確認。';
function deletion(name: string) {
  return {
    question: `確定要刪除 ${name} 嗎？`,
    consequence: '刪除後無法復原。',
    verb: '刪除',
    success: `已刪除 ${name}`,
  } as const;
}

@Component({
  selector: 'app-party-form',
  imports: [
    NzButtonModule,
    NzFlexModule,
    PartyFields,
    FieldErrors,
    ActionButton,
    NzFormModule,
    NzModalModule,
    FormFields,
    FormPage,
  ],
  providers: [ConfirmDialog],
  templateUrl: './party-form.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartyForm implements OnInit, OnDestroy {
  // Fields read party only once at init. To show a different party, the host must
  // recreate this component (for example, with @for tracking party.id).
  readonly party = input<Party>();
  readonly listLink = input.required<string>();
  readonly canSave = input.required<boolean>();
  readonly saved = output<void>();
  readonly deleted = output<void>();
  private readonly id = computed(() => this.party()?.id);
  protected readonly labels = labels;

  private readonly api = inject(LeasingService);
  private readonly dialog = inject(ConfirmDialog);
  protected readonly deleting = signal(false);
  protected readonly reason = computed(
    () =>
      this.party()?.blockedActions.find((entry) => entry.action === 'leasing.party.delete')?.reason,
  );
  protected readonly canDelete = computed(
    () =>
      this.party()?.allowedActions.includes('leasing.party.delete') &&
      !this.submission.outcomeUnknown(),
  );

  protected readonly identity = new ExistingIdentity();
  protected readonly model = new PartyFieldsModel(this.identity);
  protected readonly form = this.model.form;
  private readonly fields = viewChild.required(PartyFields);
  private readonly creation = new IdempotentSubmission(
    { name: pageNames.createParty, listName: pageNames.parties, list: '/parties' },
    (details: NewParty, key: string) => this.api.createParty(details, { 'Idempotency-Key': key }),
  );
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: computed(() => this.canSave() && !this.deleting()),
    idempotent: this.creation,
    applyEditable: (editable) => {
      setEditable(this.form, editable);
      if (editable) this.model.details.togglePersonFields(this.form.controls.category.value);
    },
  });
  protected readonly busy = computed(() => this.deleting() || this.submission.saving());
  protected readonly formState = {
    saving: this.busy,
    formErrors: this.submission.formErrors,
    outcomeUnknown: this.submission.outcomeUnknown,
    resend: this.submission.resend.bind(this.submission),
  };
  protected readonly recovery = { description: recoveryText, saved: () => this.finish() };

  ngOnInit() {
    const party = this.party();
    if (party) this.model.load(party);
  }

  ngOnDestroy() {
    this.identity.change(false);
    this.creation.forget();
  }

  private finish() {
    this.identity.change(false);
    this.saved.emit();
  }

  protected save() {
    if (this.deleting()) return;

    this.fields().save((details) =>
      this.submission.send(
        () => {
          const party = this.party();
          return party ? this.api.updateParty(party.id, details) : this.creation.submit(details);
        },
        () => this.finish(),
      ),
    );
  }

  protected confirmDelete() {
    const party = this.party();
    if (!party || !this.canDelete() || this.reason() || this.busy()) return;
    const { name, id } = party;
    this.dialog.open({
      ...deletion(name),
      destructive: true,
      request: () => {
        this.deleting.set(true);
        setEditable(this.form, false);
        return this.api.deleteParty(id).pipe(tap({ error: () => this.deleting.set(false) }));
      },
      done: () => this.deleted.emit(),
    });
  }
}
