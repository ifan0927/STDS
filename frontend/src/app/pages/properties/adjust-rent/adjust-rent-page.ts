import { HttpErrorResponse } from '@angular/common/http';
import { blockedReason, comparison, selectable, unavailablePeriod } from './adjust-rent-comparison';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { EMPTY, catchError, map, of, startWith, switchMap, tap, timer } from 'rxjs';
import {
  GetLeaseParams,
  PreviewRentAdjustmentQueryParams,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import { afterToday, formatDate, formatMoney, pickerDate } from '../../../core/format';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { RentComparisonPanel } from '../rent-comparison/rent-comparison-panel';
import { LeasingService } from '../../../api/generated/client';
import type {
  LeaseDetails,
  LeasePreview,
  AdjustRentBody,
} from '../../../api/generated/client/model';
import { checkedPathParam } from '../../../core/path-param';
import { errorState, ViewState } from '../../../core/view-state';

const missing = '找不到租約';
const labels = { fromChargeId: '起始期別', monthlyRent: '月租金' };
const back = '返回工作台';
const leave = '內容尚未儲存，仍要離開此頁面嗎？';
const uncertain = '無法確認這筆是否已儲存，仍要離開此頁面嗎？';
const heading = '無法確認是否已調整租金';
const description = '租約可能已變更，請以相同內容重新送出，或回到工作台確認。';
const adjusted = (rent: number, start: string) =>
  `已調整月租金為 ${formatMoney(rent)}，自 ${formatDate(start)} 起`;

@Component({
  selector: 'app-adjust-rent-page',
  imports: [
    ReactiveFormsModule,
    NzAlertModule,
    NzFormModule,
    NzInputModule,
    NzSelectModule,
    FieldErrors,
    FormFields,
    FormPage,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    RentComparisonPanel,
  ],
  templateUrl: './adjust-rent-page.html',
  host: { '(window:beforeunload)': 'beforeUnload($event)' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdjustRentPage {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly api = inject(LeasingService);
  private readonly messages = inject(NzMessageService);
  private readonly param = checkedPathParam('id', GetLeaseParams.shape.id);
  readonly state = signal<ViewState>({ kind: 'loading' });
  readonly lease = signal<LeaseDetails | undefined>(undefined);
  readonly periods = computed(() => selectable(this.lease()!));
  readonly blocked = computed(() =>
    this.periods().length ? undefined : blockedReason(this.lease()!),
  );
  readonly subtitle = computed(() => {
    const data = this.lease();
    return data
      ? [data.room.propertyDisplayName, data.room.number, data.tenant.name].join(' ')
      : '';
  });
  readonly title = pageNames.adjustRent;
  readonly date = formatDate;

  readonly returnTo = computed(() => ({
    label: back,
    query: {
      ...this.route.snapshot.queryParams,
      room: this.lease()!.room.id,
      lease: this.lease()!.id,
      tab: 'lease',
    },
  }));
  readonly form = inject(FormBuilder).nonNullable.group({ fromChargeId: '', monthlyRent: 0 });
  readonly fields = this.form.controls;
  readonly checks = contractChecks<
    typeof PreviewRentAdjustmentQueryParams.shape,
    keyof typeof labels
  >(PreviewRentAdjustmentQueryParams, this.fields, labels, () => undefined);
  private readonly preview = signal<LeasePreview | undefined>(undefined);
  readonly result = computed(() => {
    const data = this.preview();
    return data && comparison(this.lease()!, data);
  });
  readonly loading = signal(false);
  readonly failure = signal('');
  private expired = false;
  private readonly request = new IdempotentSubmission(null, (body: AdjustRentBody, key) =>
    this.api.adjustRent(this.lease()!.id, body, { 'Idempotency-Key': key }).pipe(
      tap({
        error: (error: unknown) => {
          this.expired = error instanceof HttpErrorResponse && error.status === 401;
        },
      }),
    ),
  );
  readonly submission = new FormSubmission({
    record: this.param,
    canSave: computed(() => this.state().kind === 'ready'),
    form: this.form,
    idempotent: this.request,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  readonly recovery = {
    heading,
    description,
    saved: () => {
      this.form.markAsPristine();
      const { fromChargeId, monthlyRent } = this.form.getRawValue();
      const start = this.periods().find((c) => c.id === fromChargeId)!.startDate!;
      this.messages.success(adjusted(monthlyRent, start));
      void this.router.navigate(['/workbench'], { queryParams: this.returnTo().query });
    },
  };

  constructor() {
    if (this.route.snapshot.data['forbidden']) {
      this.state.set({ kind: 'forbidden' });
      return;
    }
    toObservable(this.param)
      .pipe(
        switchMap((param) => {
          this.preview.set(undefined);
          this.lease.set(undefined);
          if (param.status !== 'valid') {
            this.state.set({ kind: 'notFound', title: missing });
            return EMPTY;
          }
          this.state.set({ kind: 'loading' });
          return this.api.getLease(param.value).pipe(
            switchMap((lease) => {
              this.lease.set(lease);
              const periods = this.periods();
              const first = periods.find((c) => afterToday(pickerDate(c.startDate)!)) ?? periods[0];
              this.checks.reset();
              this.form.reset({
                fromChargeId: first?.id ?? '',
                monthlyRent: first?.monthlyRent ?? 0,
              });
              this.state.set({ kind: 'ready' });
              return this.form.valueChanges.pipe(
                startWith(null),
                switchMap(() => this.compare()),
              );
            }),
            catchError((error) => {
              this.state.set(errorState(error));
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe();
  }

  private compare() {
    if (this.form.disabled || this.expired) return EMPTY;
    this.preview.set(undefined);
    this.failure.set('');
    this.loading.set(this.checks.canSubmit());
    if (!this.loading()) return EMPTY;
    for (const field of Object.values(this.fields)) {
      if (field.hasError('server')) field.updateValueAndValidity({ emitEvent: false });
    }
    const lease = this.lease()!;
    const period = this.fields.fromChargeId;
    return timer(300).pipe(
      switchMap(() => this.api.previewRentAdjustment(lease.id, this.form.getRawValue())),
      map((result) => ({ result, error: undefined })),
      catchError((error: unknown) => {
        if (error instanceof HttpErrorResponse && error.status === 401) throw error;
        return of({ result: undefined, error });
      }),
      switchMap((preview) =>
        this.api.getLease(lease.id).pipe(map((current) => ({ current, ...preview }))),
      ),
      tap(({ current, result, error }) => {
        this.lease.set(current);
        this.loading.set(false);
        if (error) throw error;
        if (this.periods().some((c) => c.id === period.value)) return this.preview.set(result);

        period.setValue('', { emitEvent: false });
        showProblemOnForm(this.form, unavailablePeriod);
      }),
      catchError((error) => {
        this.expired = error instanceof HttpErrorResponse && error.status === 401;
        const problem = readProblem(error);
        if (
          error instanceof HttpErrorResponse &&
          error.error?.code === 'leasing.rent_period_unavailable'
        ) {
          period.setValue('', { emitEvent: false });
        }
        const rentError = problem.fieldErrors.find((item) => item.field === 'monthlyRent');
        if (rentError && this.fields.monthlyRent.pristine) this.failure.set(rentError.message);
        else if (problem.fieldErrors.length) showProblemOnForm(this.form, problem);
        else this.failure.set(problem.message);
        this.loading.set(false);
        return EMPTY;
      }),
    );
  }

  save() {
    const preview = this.preview();
    if (!preview || this.form.invalid) return;
    const body = { ...this.form.getRawValue(), previewToken: preview.previewToken };
    this.submission.send(() => this.request.submit(body), this.recovery.saved);
  }

  canLeave(url: string) {
    if (url.startsWith('/login')) return true;
    if (this.submission.outcomeUnknown()) return window.confirm(uncertain);
    return !this.form.dirty || window.confirm(leave);
  }

  beforeUnload(event: BeforeUnloadEvent) {
    if (this.submission.outcomeUnknown()) event.preventDefault();
  }
}
