import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  DOCUMENT,
  DestroyRef,
  input,
  OnInit,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import {
  catchError,
  distinctUntilChanged,
  filter,
  fromEvent,
  map,
  merge,
  of,
  switchMap,
  tap,
} from 'rxjs';
import { LeasingService } from '../api/generated/client';
import type { Party } from '../api/generated/client/model';
import { partySearch } from '../core/party-option';
import { pageNames } from '../core/shared-text';
import { FieldErrors } from '../templates/field-errors/field-errors';
import { FormSection } from '../templates/form-page/form-page-frame';
import { RecordSelect } from '../templates/record-select/record-select';

function missingData(party: Party) {
  if (!party.phones.length) return party.identityDisplay ? '電話' : '電話與證號';
  return party.identityDisplay ? null : '證號';
}

@Component({
  selector: 'app-customer-field',
  imports: [ReactiveFormsModule, RouterLink, NzFormModule, FormSection, RecordSelect, FieldErrors],
  templateUrl: './customer-field.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CustomerField implements OnInit {
  static createControl() {
    return new FormControl<string | null>(null, Validators.required);
  }

  private readonly api = inject(LeasingService);
  private readonly select = viewChild.required(RecordSelect);
  readonly pageNames = pageNames;
  readonly search = partySearch(this.api);
  readonly missingOnSave = input(false);
  readonly control = input.required<FormControl<string | null>>();
  get customerId() {
    return this.control();
  }
  readonly party = signal<Party | null>(null);
  readonly submitted = signal(false);

  private readonly doc = inject(DOCUMENT);
  private readonly changes = inject(ChangeDetectorRef);
  private readonly destroy = inject(DestroyRef);

  ngOnInit() {
    const { doc, changes, destroy } = this;
    this.customerId.statusChanges
      .pipe(takeUntilDestroyed(destroy))
      .subscribe(() => changes.markForCheck());
    const returned = fromEvent(doc, 'visibilitychange').pipe(
      filter(() => doc.visibilityState === 'visible'),
      map(() => this.customerId.value),
    );
    merge(this.customerId.valueChanges.pipe(distinctUntilChanged()), returned)
      .pipe(
        switchMap((id) => {
          if (id !== this.party()?.id) this.party.set(null);
          if (!id) return of(null);
          // A lookup started before a save must not clear a newer rejection.
          const server = this.customerId.getError('server');
          return this.api.getParty(id).pipe(
            tap((party) => {
              if (server !== this.customerId.getError('server')) return;
              const missing = missingData(party);
              this.customerId.setErrors(missing ? { missing } : null);
            }),
            catchError(() => of(null)),
          );
        }),
        takeUntilDestroyed(destroy),
      )
      .subscribe((party) => {
        this.party.set(party);
        changes.markForCheck();
      });
  }

  validate(focus: boolean) {
    this.submitted.set(true);
    if (focus && this.customerId.invalid) this.select().focus();
    return this.customerId.valid;
  }
}
