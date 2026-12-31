import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { LeasingService } from '../../../api/generated/client';
import type { VoidReceiptBody } from '../../../api/generated/client/model';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';
import { FieldErrors } from '../../../templates/field-errors/field-errors';

interface VoidData {
  leaseId: string;
  receiptId: string;
  settled: boolean;
  refresh: () => Promise<boolean>;
}

const unknown = '無法確認是否已作廢，請再按「作廢」重送。';

@Component({
  selector: 'app-void-receipt-dialog',
  imports: [DialogFormFrame, ReactiveFormsModule, NzFormModule, NzInputModule, FieldErrors],
  templateUrl: './void-receipt-dialog.html',
})
export class VoidReceiptDialog extends DialogFormContent<VoidData, void> {
  private readonly api = inject(LeasingService);
  protected readonly reason = new FormControl('', { nonNullable: true });
  protected readonly form = new FormGroup({ reason: this.reason });
  private readonly attempt = new IdempotentSubmission(null, (body: VoidReceiptBody, key) =>
    this.api.voidReceipt(this.data.leaseId, this.data.receiptId, body, { 'Idempotency-Key': key }),
  );
  protected readonly submission = new FormSubmission({
    record: signal(this.data.receiptId),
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
      if (
        this.submission.formErrors().length &&
        !this.submission.outcomeUnknown() &&
        !this.reason.errors
      ) {
        void untracked(this.data.refresh);
      }
    });
  }

  protected save() {
    const saved = () => this.closeAfterSave();
    if (this.submission.outcomeUnknown()) this.submission.resend(saved);
    else this.submission.send(() => this.attempt.submit(this.form.getRawValue()), saved);
  }
}
