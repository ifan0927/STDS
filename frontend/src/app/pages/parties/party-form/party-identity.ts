import { DestroyRef, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl } from '@angular/forms';
import { NzMessageService } from 'ng-zorro-antd/message';
import { distinctUntilChanged, finalize, skip, startWith, Subscription } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { Party, PartyIdentityType } from '../../../api/generated/client/model';
import { readProblem } from '../../../core/problem';

const noIdentity = '不填寫';
const options = {
  person: [
    { value: 'national_id', label: '身分證字號' },
    { value: 'resident_permit', label: '居留證' },
    { value: 'passport', label: '護照' },
  ],
  company: [{ value: 'business_id', label: '統一編號' }],
} as const;

export class PartyIdentity {
  readonly type = new FormControl<PartyIdentityType | ''>('', { nonNullable: true });
  readonly number = new FormControl('', { nonNullable: true });
  readonly options = options;
  selectedLabel(category: Party['category']) {
    return (
      options[category].find((option) => option.value === this.type.value)?.label ?? noIdentity
    );
  }
  readonly changing = signal(false);
  readonly revealed = signal('');
  readonly loading = signal(false);
  private readonly api = inject(LeasingService);
  private readonly messages = inject(NzMessageService);
  private readonly destroy = inject(DestroyRef);
  private request?: Subscription;

  init(category: FormControl<Party['category']>, party?: Party) {
    this.type.reset(party?.identityType ?? '');
    // Enabling and disabling the form also emits valueChanges.
    category.valueChanges
      .pipe(
        startWith(category.value),
        distinctUntilChanged(),
        skip(1),
        takeUntilDestroyed(this.destroy),
      )
      .subscribe(() => this.type.reset(''));
    this.type.valueChanges
      .pipe(
        startWith(this.type.value),
        distinctUntilChanged(),
        skip(1),
        takeUntilDestroyed(this.destroy),
      )
      .subscribe(() => this.change(false));
  }

  change(active: boolean) {
    this.hide();
    this.number.reset('');
    this.changing.set(active);
  }

  hide() {
    this.request?.unsubscribe();
    this.request = undefined;
    this.revealed.set('');
  }

  show(party: Party) {
    if (this.loading() || !party.allowedActions.includes('leasing.party.view_identity')) return;
    this.loading.set(true);
    this.request = this.api
      .getPartyIdentityNumber(party.id)
      .pipe(finalize(() => this.loading.set(false)))
      .subscribe({
        next: (result) => this.revealed.set(result.identityNumber),
        error: (error: unknown) => this.messages.error(readProblem(error).message),
      });
  }

  fields() {
    const identityType = this.type.value;
    if (!identityType) return {};
    const identityNumber = this.number.value;
    return identityNumber ? { identityType, identityNumber } : { identityType };
  }
}
