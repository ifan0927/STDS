import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { LeaseChangeForm } from '../rent-comparison/lease-change-form';
import { addDays } from 'date-fns';
import { catchError, map, of } from 'rxjs';
import { defaultExpiry } from '../lease-expiry';
import { comparison } from './renewal-comparison';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { contractChecks } from '../../../core/contract-checks';
import { formatDate, formatMoney, pickerDate } from '../../../core/format';
import { pageNames } from '../../../core/shared-text';
import { DateInput } from '../../../templates/date-input/date-input';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { RentComparisonPanel } from '../rent-comparison/rent-comparison-panel';
import { PreviewRenewalQueryParams } from '../../../api/generated/zod/leasing/leasing.zod';
import type { LeaseDetails, RenewLeaseBody } from '../../../api/generated/client/model';

const labels = { endDate: '新到期日', monthlyRent: '月租金' };
const heading = '無法確認是否已續約';
const renewed = (end: string) => '已續約至 ' + formatDate(end);

function createForm() {
  return inject(FormBuilder).nonNullable.group({ endDate: '', monthlyRent: 0 });
}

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
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RenewalPage extends LeaseChangeForm<ReturnType<typeof createForm>> {
  protected createForm() {
    return createForm();
  }

  protected unknownHeading() {
    return heading;
  }

  readonly price = signal<number | undefined>(undefined);
  readonly title = pageNames.renewLease;
  readonly date = formatDate;
  readonly money = formatMoney;
  readonly fields = this.form.controls;
  readonly checks = contractChecks<typeof PreviewRenewalQueryParams.shape, keyof typeof labels>(
    PreviewRenewalQueryParams,
    this.fields,
    labels,
    () => undefined,
  );
  readonly result = computed(() => {
    const data = this.preview();
    return data && comparison(this.lease()!, data);
  });

  protected override prepare(lease: LeaseDetails) {
    return this.api.getRoom(lease.room.id).pipe(
      catchError(() => of(undefined)),
      map((room) => {
        this.price.set(room?.rents.find((r) => r.cycle === lease.cycle)?.monthlyRent);
        return lease;
      }),
    );
  }

  protected defaults(lease: LeaseDetails) {
    this.form.reset({
      endDate: defaultExpiry(
        addDays(pickerDate(lease.endDate)!, 1),
        pickerDate(lease.startDate)!.getDate(),
      ),
      monthlyRent: lease.charges.filter((c) => c.kind === 'rent').at(-1)!.monthlyRent!,
    });
  }

  protected savedMessage() {
    return renewed(this.fields.endDate.value);
  }

  protected previewChange(id: string) {
    return this.api.previewRenewal(id, this.form.getRawValue());
  }

  protected submitChange(id: string, body: RenewLeaseBody, key: string) {
    return this.api.renewLease(id, body, { 'Idempotency-Key': key });
  }
}
