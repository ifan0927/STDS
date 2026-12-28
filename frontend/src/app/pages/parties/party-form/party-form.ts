import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  input,
  OnInit,
  OnDestroy,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DateInput } from '../../../templates/date-input/date-input';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { afterToday } from '../../../core/format';
import { tap } from 'rxjs';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { ActionButton } from '../../../templates/action-button/action-button';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { LeasingService } from '../../../api/generated/client';
import type { Party } from '../../../api/generated/client/model';
import { NewParty, newPartyPhonesMax } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';
import { RowList } from '../../../core/row-list';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { RepeatableRows } from '../../../templates/repeatable-rows/repeatable-rows';

import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { PartyDetails } from './party-details';
import { PartyIdentity } from './party-identity';

const labels = {
  category: '類別',
  name: '名稱',
  identityType: '證號類別',
  identityNumber: '證號',
  phones: '電話',
  birthDate: '生日',
  occupation: '職業',
  registeredAddress: '戶籍地址',
  emergencyContact: '緊急聯絡人',
};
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
    NzSelectModule,
    FieldErrors,
    ReactiveFormsModule,
    ActionButton,
    NzFormModule,
    NzInputModule,
    NzModalModule,
    NzRadioModule,
    DateInput,
    NzGridModule,
    FormSection,
    FormFields,
    FormPage,
    RepeatableRows,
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
  protected readonly max = newPartyPhonesMax;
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

  protected readonly phones = new RowList(() => new FormControl('', { nonNullable: true }), true);
  protected readonly identity = new PartyIdentity();
  protected readonly details = new PartyDetails();
  protected readonly form = new FormGroup({
    identityType: this.identity.type,
    identityNumber: this.identity.number,
    category: new FormControl<NewParty['category']>('person', { nonNullable: true }),
    name: new FormControl('', { nonNullable: true }),
    phones: this.phones,
    ...this.details.controls,
  });
  protected readonly afterToday = afterToday;
  protected readonly futureBirthday = signal(false);
  private readonly birthday = viewChild(DateInput);
  private readonly rows = viewChild(RepeatableRows);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  // Validate only the fields currently shown on the form.
  protected readonly checks = contractChecks<Pick<typeof NewParty.shape, keyof typeof labels>>(
    NewParty,
    this.form.controls,
    labels,
    (name, index) => {
      if (index !== undefined) this.rows()?.focus(index);
      else this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus();
    },
  );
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
      if (editable) this.details.togglePersonFields(this.form.controls.category.value);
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

  constructor() {
    this.form.controls.category.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => {
      if (this.form.controls.category.enabled)
        this.details.togglePersonFields(this.form.controls.category.value);
    });
  }

  ngOnInit() {
    const party = this.party();
    if (!party) {
      this.identity.init(this.form.controls.category);
      this.phones.push(this.phones.createRow());
      return;
    }
    const { name, category, phones } = party;
    for (const number of phones.length ? phones : ['']) {
      this.phones.push(new FormControl(number, { nonNullable: true }));
    }
    this.form.reset({
      name,
      category,
      phones: this.phones.getRawValue(),
      birthDate: party.birthDate ?? '',
      registeredAddress: party.registeredAddress ?? '',
      occupation: party.occupation ?? '',
      emergencyContact: party.emergencyContact ?? '',
    });
    this.identity.init(this.form.controls.category, party);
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
    const birthday = this.birthday();
    if (!birthday) this.futureBirthday.set(false);
    else if (!birthday.check()) {
      this.host.nativeElement.querySelector<HTMLInputElement>('#birthDate')?.focus();
      return;
    }
    this.checks.save(() =>
      this.submission.send(
        () => {
          const { category, name } = this.form.getRawValue();
          const details = {
            category,
            name,
            ...this.identity.fields(),
            phones: this.phones.requestValues(),
            ...this.details.fields(),
          };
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
