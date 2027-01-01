import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { LeasingService } from '../../../api/generated/client';
import type { AdjustedCharge, LeaseCharge } from '../../../api/generated/client/model';
import { AdjustChargeBody } from '../../../api/generated/zod/index.zod';
import { contractChecks } from '../../../core/contract-checks';
import { formatMoney } from '../../../core/format';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { adjustmentAmount } from '../../../lease-fields/collection';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';
import { FieldErrors } from '../../../templates/field-errors/field-errors';

interface Adjustment {
  leaseId: string;
  charge: LeaseCharge;
  currentAmount: () => number;
  refresh: () => Promise<boolean>;
}

const unknown = '無法確認是否已調整，請再按「儲存」重送。';
const labels = { amount: '應繳金額' };

@Component({
  selector: 'app-adjust-charge-dialog',
  imports: [DialogFormFrame, ReactiveFormsModule, NzFormModule, NzInputModule, FieldErrors],
  templateUrl: './adjust-charge-dialog.html',
})
export class AdjustChargeDialog extends DialogFormContent<Adjustment, number> {
  private readonly api = inject(LeasingService);
  protected readonly current = computed(() => formatMoney(this.data.currentAmount()));
  protected readonly amount = new FormControl(this.data.charge.amountDue);
  protected readonly form = new FormGroup({ amount: this.amount });
  protected readonly parseAmount = adjustmentAmount;
  protected readonly checks = contractChecks(AdjustChargeBody, this.form.controls, labels, () =>
    document.getElementById('adjust-amount')?.focus(),
  );
  private readonly attempt = new IdempotentSubmission(null, (body: { amount: number }, key) =>
    this.api.adjustCharge(this.data.leaseId, this.data.charge.id, body, { 'Idempotency-Key': key }),
  );
  protected readonly submission = new FormSubmission({
    record: signal(this.data.charge.id),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
    idempotent: this.attempt,
  });

  protected readonly feedback = {
    saving: this.submission.saving,
    formErrors: computed(() =>
      this.submission.outcomeUnknown()
        ? [unknown, ...this.submission.formErrors()]
        : this.submission.formErrors(),
    ),
  };

  constructor() {
    super();
    effect(() => {
      if (this.submission.formErrors().length && !this.submission.outcomeUnknown()) {
        void untracked(this.data.refresh);
      }
    });
  }

  protected save() {
    const saved = (result: AdjustedCharge) => this.closeAfterSave(result.amountDue);
    if (this.submission.outcomeUnknown()) this.submission.resend(saved);
    else
      this.checks.save(() =>
        this.submission.send(() => this.attempt.submit({ amount: this.amount.value! }), saved),
      );
  }
}
