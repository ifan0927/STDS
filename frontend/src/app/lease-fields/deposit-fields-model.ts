import { inject } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder } from '@angular/forms';
import type { ReceiptMethod } from '../api/generated/client/model';
import { PreviewRentPeriodsQueryParams } from '../api/generated/zod/leasing/leasing.zod';
import { NewLease } from '../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../core/contract-checks';
import { formatDateTime, typedPickerDate } from '../core/format';

const labels = {
  'deposit.amount': '押金',
  'deposit.receipt.method': '押金收款方式',
  'deposit.receipt.receivedDate': '押金收款日期',
};

export function taipeiToday() {
  return formatDateTime(new Date().toISOString()).slice(0, 10);
}

export class DepositFieldsModel {
  private readonly fb = inject(FormBuilder).nonNullable;
  readonly amount = this.fb.control(0);
  readonly currentAmount = toSignal(this.amount.valueChanges, { initialValue: this.amount.value });
  readonly received = this.fb.control(true);
  readonly receipt = this.fb.group({
    method: this.fb.control<ReceiptMethod>('transfer'),
    receivedDate: '',
  });
  readonly form = this.fb.group({ amount: this.amount, receipt: this.receipt });
  private firstError?: keyof typeof labels;
  readonly checks = contractChecks<typeof NewLease.shape, keyof typeof labels>(
    NewLease,
    { deposit: this.form },
    labels,
    (name) => (this.firstError = name),
  );

  constructor() {
    this.amount.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => this.toggleReceipt());
    this.received.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => this.toggleReceipt());
  }

  private toggleReceipt() {
    const visible = this.received.enabled && this.amount.value > 0 && this.received.value;
    if (visible === this.receipt.enabled) return;
    if (visible) this.receipt.enable();
    else this.receipt.disable();
  }

  reset() {
    this.checks.reset();
    this.received.reset();
  }

  updateDefaults(rent: number, start: string) {
    if (
      !this.amount.dirty &&
      PreviewRentPeriodsQueryParams.shape.monthlyRent.safeParse(rent).success
    ) {
      this.amount.setValue(rent * 2);
    }
    const date = this.receipt.controls.receivedDate;
    const today = taipeiToday();
    if (!date.dirty) date.setValue(typedPickerDate(start) && start < today ? start : today);
  }

  validate(): keyof typeof labels | undefined {
    this.firstError = undefined;
    this.checks.save(() => undefined);
    return this.firstError;
  }
}
