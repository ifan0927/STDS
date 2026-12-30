import { inject, signal } from '@angular/core';
import { catchError, EMPTY, switchMap, tap, timer } from 'rxjs';

import { LeasingService } from '../../../api/generated/client';
import type { RentPreview, Room } from '../../../api/generated/client/model';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import type { LeaseFormPage } from './lease-form-page';

export class RentPreviewState {
  private readonly api = inject(LeasingService);
  readonly result = signal<RentPreview | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');

  constructor(
    private readonly form: LeaseFormPage['form'],
    private readonly canSubmit: () => boolean,
  ) {}

  request(room: Room) {
    this.failure.set('');
    this.loading.set(this.canSubmit());
    if (!this.loading()) {
      this.result.set(undefined);
      return EMPTY;
    }
    const { startDate, endDate, monthlyRent, cycle } = this.form.getRawValue();
    const params = { startDate, endDate, monthlyRent, cycle };
    return timer(300).pipe(
      switchMap(() => this.api.previewRentPeriods(room.id, params)),
      tap((result) => {
        this.result.set(result);
        this.loading.set(false);
      }),
      catchError((error) => {
        const problem = readProblem(error);
        showProblemOnForm(this.form, problem);
        this.failure.set(problem.message);
        this.loading.set(false);
        this.result.set(undefined);
        return EMPTY;
      }),
    );
  }
}
