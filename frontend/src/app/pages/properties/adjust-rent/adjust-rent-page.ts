import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { LeaseChangeForm } from '../rent-comparison/lease-change-form';
import { HttpErrorResponse } from '@angular/common/http';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import { blockedReason, comparison, selectable, unavailablePeriod } from './adjust-rent-comparison';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { contractChecks } from '../../../core/contract-checks';
import { afterToday, formatDate, formatMoney, pickerDate } from '../../../core/format';
import { pageNames } from '../../../core/shared-text';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { RentComparisonPanel } from '../rent-comparison/rent-comparison-panel';
import { PreviewRentAdjustmentQueryParams } from '../../../api/generated/zod/leasing/leasing.zod';
import type { AdjustRentBody } from '../../../api/generated/client/model';

const labels = { fromChargeId: '起始期別', monthlyRent: '月租金' };
const heading = '無法確認是否已調整租金';
const adjusted = (rent: number, start: string) =>
  `已調整月租金為 ${formatMoney(rent)}，自 ${formatDate(start)} 起`;

function createForm() {
  return inject(FormBuilder).nonNullable.group({ fromChargeId: '', monthlyRent: 0 });
}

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
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdjustRentPage extends LeaseChangeForm<ReturnType<typeof createForm>> {
  protected createForm() {
    return createForm();
  }

  protected unknownHeading() {
    return heading;
  }

  readonly periods = computed(() => selectable(this.lease()!));
  readonly blocked = computed(() =>
    this.periods().length ? undefined : blockedReason(this.lease()!),
  );
  readonly title = pageNames.adjustRent;
  readonly date = formatDate;

  readonly fields = this.form.controls;
  readonly checks = contractChecks<
    typeof PreviewRentAdjustmentQueryParams.shape,
    keyof typeof labels
  >(PreviewRentAdjustmentQueryParams, this.fields, labels, () => undefined);
  readonly result = computed(() => {
    const data = this.preview();
    return data && comparison(this.lease()!, data);
  });

  protected defaults() {
    const periods = this.periods();
    const first = periods.find((c) => afterToday(pickerDate(c.startDate)!)) ?? periods[0];

    this.form.reset({
      fromChargeId: first?.id ?? '',
      monthlyRent: first?.monthlyRent ?? 0,
    });
  }

  protected savedMessage() {
    const { fromChargeId, monthlyRent } = this.form.getRawValue();
    const start = this.periods().find((c) => c.id === fromChargeId)!.startDate!;
    return adjusted(monthlyRent, start);
  }

  protected override readonly refreshOnError = true;
  protected override canPreview() {
    if (!this.checks.canSubmit()) return false;
    this.clearServerErrors(false);
    return true;
  }

  protected override acceptPreview() {
    const period = this.fields.fromChargeId;
    if (this.periods().some((c) => c.id === period.value)) return true;
    period.setValue('', { emitEvent: false });
    showProblemOnForm(this.form, unavailablePeriod);
    return false;
  }

  protected override showError(error: unknown) {
    const period = this.fields.fromChargeId;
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
  }

  protected previewChange(id: string) {
    return this.api.previewRentAdjustment(id, this.form.getRawValue());
  }

  protected submitChange(id: string, body: AdjustRentBody, key: string) {
    return this.api.adjustRent(id, body, { 'Idempotency-Key': key });
  }
}
