import {
  ChangeDetectionStrategy,
  Component,
  input,
  output,
  ElementRef,
  inject,
  computed,
  OnInit,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { map, pairwise } from 'rxjs';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { NzCheckboxModule } from 'ng-zorro-antd/checkbox';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NgTemplateOutlet } from '@angular/common';
import { LeasingService } from '../../../api/generated/client';
import type { Facility, Property, PropertyParty } from '../../../api/generated/client/model';
import { NewProperty } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { CurrentUser } from '../../../core/current-user';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { pageNames } from '../../../core/shared-text';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { RecordSelect, RecordSearch } from '../../../templates/record-select/record-select';

function partyOption({ id, name, category, phones }: PropertyParty) {
  const type = category === 'person' ? '個人' : '公司';
  const count = phones.length > 1 ? `（共 ${phones.length} 筆）` : '';
  return { id, primary: name, secondary: `${type}，${phones[0] ?? '沒有電話'}${count}` };
}

function facilityOption({ id, name, status }: Facility) {
  return { value: id, label: status === 'inactive' ? name + '（已停用）' : name };
}

const labels = {
  name: '名稱',
  shortName: '簡稱',
  address: '地址',
  landlordId: '房東',
  contactId: '聯絡人',
  facilityIds: '公共設施',
  facilityNote: '設施備註',
  note: '備註',
};
const recoveryText = '物業可能已新增。請以相同內容重新送出，或回到清單確認。';

@Component({
  selector: 'app-property-form',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzCheckboxModule,
    NzFormModule,
    NzInputModule,
    FormFields,
    FormPage,
    FormSection,
    NgTemplateOutlet,
    RecordSelect,
  ],
  templateUrl: './property-form.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyForm implements OnInit {
  readonly property = input<Property>();
  readonly facilities = input.required<Facility[]>();
  protected readonly options = computed(() => {
    const original = new Set(this.property()?.facilities.map(({ id }) => id));
    return this.facilities()
      .filter(
        (item) => item.category === 'public' && (item.status === 'active' || original.has(item.id)),
      )
      .map(facilityOption);
  });
  private readonly id = computed(() => this.property()?.id);
  protected readonly currentLandlord = computed(() => {
    const landlord = this.property()?.landlord;
    return landlord ? partyOption(landlord) : null;
  });
  protected readonly currentContact = computed(() => {
    const contact = this.property()?.contact;
    return contact ? partyOption(contact) : null;
  });
  readonly listLink = input.required<string>();
  readonly canSave = input.required<boolean>();
  readonly saved = output<void>();
  protected readonly pageNames = pageNames;
  protected readonly labels = labels;
  protected readonly notes = ['facilityNote', 'note'] as const;
  // The input cap is 2,000; PropertyNote allows 4,000 UTF-16 units on the wire.
  protected readonly noteMax = 2000;
  protected readonly serverErrors = serverErrors;
  private readonly api = inject(LeasingService);
  private readonly user = inject(CurrentUser);
  protected readonly canAddParty = computed(
    () => this.canSave() && this.user.can('leasing.party.create'),
  );
  protected readonly search: RecordSearch = (q, pageSize) =>
    this.api.listParties({ page: 1, pageSize, ...(q ? { q } : {}) }).pipe(
      map(({ items, total }) => ({
        items: items.map(partyOption),
        hasMore: total > items.length,
      })),
    );

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true }),
    shortName: new FormControl('', { nonNullable: true }),
    address: new FormControl('', { nonNullable: true }),
    landlordId: new FormControl<string | null>(null),
    contactId: new FormControl<string | null>(null),
    facilityIds: new FormControl<string[]>([], { nonNullable: true }),
    facilityNote: new FormControl('', { nonNullable: true }),
    note: new FormControl('', { nonNullable: true }),
  });
  private readonly landlord = viewChild.required<RecordSelect>('landlord');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly checks = contractChecks(NewProperty, this.form.controls, labels, (name) => {
    if (name === 'landlordId') this.landlord().focus();
    else this.host.nativeElement.querySelector<HTMLElement>('#' + name)?.focus();
  });
  private readonly creation = new IdempotentSubmission((body: NewProperty, key: string) =>
    this.api.createProperty(body, { 'Idempotency-Key': key }),
  );
  private readonly request = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: this.canSave,
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  protected readonly submission = {
    saving: this.request.saving,
    outcomeUnknown: this.request.outcomeUnknown,
    resend: this.request.resend.bind(this.request),
    // Indexed facility errors can repeat the problem title above the form.
    formErrors: computed(() => [...new Set(this.request.formErrors())]),
  };
  protected readonly recovery = { description: recoveryText, saved: () => this.saved.emit() };

  constructor() {
    const { landlordId, contactId } = this.form.controls;
    landlordId.valueChanges.pipe(pairwise(), takeUntilDestroyed()).subscribe(([previous, next]) => {
      if (previous !== null && previous !== next && contactId.value === previous) {
        contactId.reset();
      }
    });
  }

  ngOnInit() {
    const property = this.property();
    if (!property) return;
    const { name, shortName, address, landlord, facilityNote, note } = property;
    this.form.reset({
      name,
      shortName,
      address,
      landlordId: landlord.id,
      contactId: this.currentContact()?.id ?? null,
      facilityIds: property.facilities.map(({ id }) => id),
      facilityNote,
      note,
    });
  }

  protected save() {
    this.checks.save(() => {
      const { landlordId, contactId, ...details } = this.form.getRawValue();
      if (landlordId === null) return;
      const body = { ...details, landlordId, ...(contactId === null ? {} : { contactId }) };
      const id = this.id();
      this.request.send(
        () => (id === undefined ? this.creation.submit(body) : this.api.updateProperty(id, body)),
        () => this.saved.emit(),
      );
    });
  }
}
