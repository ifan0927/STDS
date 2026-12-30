import { DestroyRef, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl } from '@angular/forms';
import { distinctUntilChanged, skip, startWith } from 'rxjs';
import type { Party, PartyIdentityType } from '../api/generated/client/model';

const noIdentity = '不填寫';
const options = {
  person: [
    { value: 'national_id', label: '身分證字號' },
    { value: 'resident_permit', label: '居留證' },
    { value: 'passport', label: '護照' },
  ],
  company: [{ value: 'business_id', label: '統一編號' }],
} as const;

export class IdentityInput {
  constructor(private readonly required = false) {}
  readonly type = new FormControl<PartyIdentityType | ''>('', { nonNullable: true });
  readonly number = new FormControl('', { nonNullable: true });
  readonly options = options;
  selectedLabel(category: Party['category']) {
    return (
      options[category].find((option) => option.value === this.type.value)?.label ?? noIdentity
    );
  }
  private readonly destroy = inject(DestroyRef);
  init(category: FormControl<Party['category']>) {
    // Enabling and disabling the form also emits valueChanges.
    category.valueChanges
      .pipe(
        startWith(category.value),
        distinctUntilChanged(),
        skip(1),
        takeUntilDestroyed(this.destroy),
      )
      .subscribe((value) => this.type.reset(this.required ? options[value][0].value : ''));
    this.type.valueChanges
      .pipe(
        startWith(this.type.value),
        distinctUntilChanged(),
        skip(1),
        takeUntilDestroyed(this.destroy),
      )
      .subscribe(() => this.clear());
  }

  clear() {
    this.number.reset('');
  }

  fields() {
    const identityType = this.type.value;
    if (!identityType) return {};
    const identityNumber = this.number.value;
    return identityNumber ? { identityType, identityNumber } : { identityType };
  }
}
