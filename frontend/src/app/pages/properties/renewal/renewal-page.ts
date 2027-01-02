import { HttpErrorResponse } from '@angular/common/http';
import { comparison } from './renewal-comparison';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { addMonths } from 'date-fns';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { EMPTY, catchError, map, of, startWith, switchMap, tap, timer } from 'rxjs';
import {
  GetLeaseParams,
  PreviewRenewalQueryParams,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import { calendarDate, formatDate, formatMoney, pickerDate } from '../../../core/format';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';
import { DateInput } from '../../../templates/date-input/date-input';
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
  RenewLeaseBody,
} from '../../../api/generated/client/model';
import { checkedPathParam } from '../../../core/path-param';
import { errorState, ViewState } from '../../../core/view-state';

const missing = '找不到租約';
const labels = { endDate: '新到期日', monthlyRent: '月租金' };
const back = '返回工作台';
const leave = '內容尚未儲存，仍要離開此頁面嗎？';
const uncertain = '無法確認這筆是否已儲存，仍要離開此頁面嗎？';
const heading = '無法確認是否已續約';
const description = '租約可能已變更，請以相同內容重新送出，或回到工作台確認。';
const renewed = (end: string) => '已續約至 ' + formatDate(end);

@Component({
  selector: 'app-renewal-page',
  imports: [
    ReactiveFormsModule,
    NzFormModule,
    NzInputModule,
    DateInput,
    FieldErrors,
    FormFields,
    FormPage,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    RentComparisonPanel,
  ],
  templateUrl: './renewal-page.html',
  host: { '(window:beforeunload)': 'beforeUnload($event)' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RenewalPage {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly api = inject(LeasingService);
  private readonly messages = inject(NzMessageService);
  private readonly param = checkedPathParam('id', GetLeaseParams.shape.id);
  readonly state = signal<ViewState>({ kind: 'loading' });
  readonly lease = signal<LeaseDetails | undefined>(undefined);
  readonly price = signal<number | undefined>(undefined);
  readonly subtitle = computed(() => {
    const data = this.lease();
    return data
      ? [data.room.propertyDisplayName, data.room.number, data.tenant.name].join(' ')
      : '';
  });
  readonly title = pageNames.renewLease;
  readonly date = formatDate;
  readonly money = formatMoney;
  readonly returnTo = computed(() => ({
    label: back,
    query: { room: this.lease()!.room.id, lease: this.lease()!.id, tab: 'lease' },
  }));
  readonly form = inject(FormBuilder).nonNullable.group({ endDate: '', monthlyRent: 0 });
  readonly fields = this.form.controls;
  readonly checks = contractChecks<typeof PreviewRenewalQueryParams.shape, keyof typeof labels>(
    PreviewRenewalQueryParams,
    this.fields,
    labels,
    () => undefined,
  );
  private readonly preview = signal<LeasePreview | undefined>(undefined);
  readonly result = computed(() => {
    const data = this.preview();
    return data && comparison(this.lease()!, data);
  });
  readonly loading = signal(false);
  readonly failure = signal('');
  private expired = false;
  private refresh = false;
  private readonly request = new IdempotentSubmission(null, (body: RenewLeaseBody, key) =>
    this.api.renewLease(this.lease()!.id, body, { 'Idempotency-Key': key }).pipe(
      tap({
        error: (error: unknown) => {
          this.expired = error instanceof HttpErrorResponse && error.status === 401;
          this.refresh = !this.expired;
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
      this.messages.success(renewed(this.fields.endDate.value));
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
          this.refresh = false;
          if (param.status !== 'valid') {
            this.state.set({ kind: 'notFound', title: missing });
            return EMPTY;
          }
          this.state.set({ kind: 'loading' });
          return this.api.getLease(param.value).pipe(
            switchMap((lease) =>
              this.api.getRoom(lease.room.id).pipe(map((room) => ({ lease, room }))),
            ),
            switchMap(({ lease, room }) => {
              this.lease.set(lease);
              this.price.set(room.rents.find((r) => r.cycle === lease.cycle)?.monthlyRent);
              this.checks.reset();
              this.form.reset({
                endDate: calendarDate(addMonths(pickerDate(lease.endDate)!, 12)),
                monthlyRent: lease.charges.filter((c) => c.kind === 'rent').at(-1)!.monthlyRent!,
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
    for (const field of Object.values(this.fields)) {
      if (field.hasError('server'))
        field.updateValueAndValidity({ onlySelf: true, emitEvent: false });
    }
    this.preview.set(undefined);
    this.failure.set('');
    this.loading.set(this.checks.canSubmit());
    if (!this.loading()) return EMPTY;
    const lease = this.lease()!;
    return timer(300).pipe(
      switchMap(() => (this.refresh ? this.api.getLease(lease.id) : of(lease))),
      switchMap((current) => {
        this.refresh = false;
        this.lease.set(current);
        return this.api.previewRenewal(current.id, this.form.getRawValue());
      }),
      tap((result) => {
        this.preview.set(result);
        this.loading.set(false);
      }),
      catchError((error) => {
        this.expired = error instanceof HttpErrorResponse && error.status === 401;
        const problem = readProblem(error);
        showProblemOnForm(this.form, problem);
        if (!problem.fieldErrors.length) this.failure.set(problem.message);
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
    if (this.expired) return;
    if (this.form.dirty || this.submission.outcomeUnknown()) event.preventDefault();
  }
}
