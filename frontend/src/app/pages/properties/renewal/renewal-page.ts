import { showProblemOnForm } from '../../../core/problem';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { addMonths } from 'date-fns';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { EMPTY, startWith, switchMap, timer } from 'rxjs';
import { PreviewRentPeriodsQueryParams } from '../../../api/generated/zod/leasing/leasing.zod';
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
import { RentComparisonPanel, RentComparison } from '../rent-comparison/rent-comparison-panel';
import { Renewal, walkthrough } from './renewal-walkthrough';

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
  private readonly subtitle = this.router.currentNavigation()?.extras.state?.['subtitle'];
  private readonly messages = inject(NzMessageService);
  private readonly params = toSignal(this.route.paramMap, { requireSync: true });
  readonly lease = computed(() =>
    walkthrough(this.params().get('id')!, this.route.snapshot.queryParams['room'], this.subtitle),
  );
  readonly state = computed(() =>
    this.route.snapshot.data['forbidden'] ? { kind: 'forbidden' as const } : this.lease().state,
  );
  readonly title = pageNames.renewLease;
  readonly date = formatDate;
  readonly money = formatMoney;
  readonly returnTo = computed(() => ({ label: back, query: this.lease().query }));
  readonly form = inject(FormBuilder).nonNullable.group({ endDate: '', monthlyRent: 0 });
  readonly fields = this.form.controls;
  readonly checks = contractChecks<typeof PreviewRentPeriodsQueryParams.shape, keyof typeof labels>(
    PreviewRentPeriodsQueryParams,
    this.fields,
    labels,
    () => undefined,
  );
  readonly result = signal<RentComparison | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');
  private readonly request = new IdempotentSubmission(null, (body: Renewal, key) =>
    this.lease().save(body, key),
  );
  readonly submission = new FormSubmission({
    record: this.lease,
    canSave: computed(() => this.state().kind === 'ready'),
    form: this.form,
    idempotent: this.request,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  readonly recovery = {
    heading,
    description,
    saved: (body: Renewal) => {
      this.form.markAsPristine();
      this.messages.success(renewed(body.endDate));
      void this.router.navigate(['/workbench'], { queryParams: this.lease().query });
    },
  };

  constructor() {
    this.route.paramMap
      .pipe(
        switchMap(() => {
          if (this.state().kind !== 'ready') return EMPTY;
          const lease = this.lease();
          this.checks.reset();
          this.form.reset(
            {
              endDate: lease.exampleEnd ?? calendarDate(addMonths(pickerDate(lease.endDate)!, 12)),
              monthlyRent: lease.exampleRent ?? lease.monthlyRent,
            },
            { emitEvent: false },
          );
          return this.form.valueChanges.pipe(startWith(null));
        }),
        switchMap(() => {
          if (this.form.disabled) return EMPTY;
          if (this.fields.endDate.hasError('server'))
            this.fields.endDate.updateValueAndValidity({ onlySelf: true, emitEvent: false });
          this.result.set(undefined);
          this.failure.set('');
          this.loading.set(this.checks.canSubmit());
          return this.loading() ? timer(300) : EMPTY;
        }),
        takeUntilDestroyed(),
      )
      .subscribe(() => {
        this.loading.set(false);
        const reply = this.lease().preview(this.form.getRawValue());
        if ('error' in reply) {
          showProblemOnForm(this.form, {
            message: reply.error,
            fieldErrors: [{ field: 'endDate', message: reply.error }],
          });
        } else if ('failure' in reply) this.failure.set(reply.failure);
        else this.result.set(reply.comparison);
      });
  }

  save() {
    if (!this.result()) return;
    this.submission.send(() => this.request.submit(this.form.getRawValue()), this.recovery.saved);
  }

  canLeave(url: string) {
    if (url.startsWith('/login')) return true;
    if (this.submission.outcomeUnknown()) return window.confirm(uncertain);
    return !this.form.dirty || window.confirm(leave);
  }

  beforeUnload(event: BeforeUnloadEvent) {
    if (this.form.dirty || this.submission.outcomeUnknown()) event.preventDefault();
  }
}
