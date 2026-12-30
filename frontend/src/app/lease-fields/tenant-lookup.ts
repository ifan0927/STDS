import { inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  catchError,
  distinctUntilChanged,
  merge,
  of,
  skip,
  startWith,
  Subject,
  switchMap,
} from 'rxjs';
import { LeasingService } from '../api/generated/client';
import type { Party, PartyIdentityQuery } from '../api/generated/client/model';
import { PartyIdentityQuery as querySchema } from '../api/generated/zod/stdsApi.schemas.zod';
import type { PartyFieldsModel } from '../party-fields/party-fields-model';

export class TenantLookup {
  readonly match = signal<Party | null>(null);
  private readonly requests = new Subject<PartyIdentityQuery | null>();

  constructor(private readonly party: PartyFieldsModel) {
    const api = inject(LeasingService);
    const { category, identityType, identityNumber } = party.form.controls;
    // Source changes and saves enable or disable controls without changing the identity.
    merge(
      ...[category, identityType, identityNumber].map((control) =>
        control.valueChanges.pipe(startWith(control.value), distinctUntilChanged(), skip(1)),
      ),
    )
      .pipe(takeUntilDestroyed())
      .subscribe(() => this.requests.next(null));

    this.requests
      .pipe(
        switchMap((query) =>
          query ? api.findPartyByIdentity(query).pipe(catchError(() => of(null))) : of(null),
        ),
        takeUntilDestroyed(),
      )
      .subscribe((party) => this.match.set(party));
  }

  lookup(afterConflict = false) {
    const { category, identityType, identityNumber } = this.party.form.controls;
    // Any identity edit clears the match synchronously. A save conflict always refreshes it.
    if (!afterConflict && (this.match() || !identityNumber.valid)) return;
    // The input emits before focusout reaches the form item's validation handler.
    if (!querySchema.shape.identityNumber.safeParse(identityNumber.value).success) return;
    if (!identityType.value || !identityNumber.value.trim()) return;
    this.requests.next({
      category: category.value,
      identityType: identityType.value,
      identityNumber: identityNumber.value,
    });
  }
}
