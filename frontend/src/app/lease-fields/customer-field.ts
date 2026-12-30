import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  DOCUMENT,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { catchError, filter, fromEvent, map, merge, of, switchMap } from 'rxjs';
import { LeasingService } from '../api/generated/client';
import type { Party } from '../api/generated/client/model';
import { partySearch } from '../core/party-option';
import { pageNames } from '../core/shared-text';
import { FormSection } from '../templates/form-page/form-page-frame';
import { RecordSelect } from '../templates/record-select/record-select';

function missingData(party: Party) {
  if (!party.phones.length) return party.identityDisplay ? '電話' : '電話與證號';
  return party.identityDisplay ? null : '證號';
}

@Component({
  selector: 'app-customer-field',
  imports: [ReactiveFormsModule, RouterLink, NzFormModule, FormSection, RecordSelect],
  templateUrl: './customer-field.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CustomerField {
  private readonly api = inject(LeasingService);
  private readonly select = viewChild.required(RecordSelect);
  readonly pageNames = pageNames;
  readonly search = partySearch(this.api);
  readonly customerId = new FormControl<string | null>(null, Validators.required);
  readonly party = signal<Party | null>(null);
  readonly submitted = signal(false);

  constructor() {
    const doc = inject(DOCUMENT);
    const changes = inject(ChangeDetectorRef);
    const returned = fromEvent(doc, 'visibilitychange').pipe(
      filter(() => doc.visibilityState === 'visible'),
      map(() => this.customerId.value),
    );
    merge(this.customerId.valueChanges, returned)
      .pipe(
        switchMap((id) => {
          if (id !== this.party()?.id) this.party.set(null);
          return id ? this.api.getParty(id).pipe(catchError(() => of(null))) : of(null);
        }),
        takeUntilDestroyed(),
      )
      .subscribe((party) => {
        this.party.set(party);
        changes.markForCheck();
        const missing = party && missingData(party);
        if (this.customerId.value) this.customerId.setErrors(missing ? { missing } : null);
      });
  }

  validate(focus: boolean) {
    this.submitted.set(true);
    if (focus && this.customerId.invalid) this.select().focus();
    return this.customerId.valid;
  }
}
