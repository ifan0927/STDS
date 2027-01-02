import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzModalRef } from 'ng-zorro-antd/modal';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { LeasingService } from '../../../api/generated/client';
import type { VoidLeaseBody } from '../../../api/generated/client/model';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';
import { FieldErrors } from '../../../templates/field-errors/field-errors';

interface VoidData {
  leaseId: string;
  restoreFocus: () => void;
  hasOthers: boolean;
  refresh: (result: 'cancelled' | 'rejected') => void;
}

const unknown = '無法確認是否已作廢，請再按「作廢」重送。';

@Component({
  selector: 'app-void-lease-dialog',
  imports: [DialogFormFrame, ReactiveFormsModule, NzFormModule, NzInputModule, FieldErrors],
  templateUrl: './void-lease-dialog.html',
})
export class VoidLeaseDialog extends DialogFormContent<VoidData, void> {
  private readonly api = inject(LeasingService);
  protected readonly reason = new FormControl('', { nonNullable: true });
  protected readonly form = new FormGroup({ reason: this.reason });
  private readonly attempt = new IdempotentSubmission(null, (body: VoidLeaseBody, key) =>
    this.api.voidLease(this.data.leaseId, body, { 'Idempotency-Key': key }),
  );
  protected readonly request = new FormSubmission({
    record: signal(this.data.leaseId),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
    idempotent: this.attempt,
  });

  protected readonly submission = {
    abandon: () => {
      this.request.abandon();
      if (this.request.saving() || this.request.outcomeUnknown()) this.data.refresh('cancelled');
    },
  };

  protected readonly feedback = {
    saving: this.request.saving,
    formErrors: computed(() =>
      this.request.outcomeUnknown()
        ? [unknown, ...this.request.formErrors()]
        : this.request.formErrors(),
    ),
  };

  constructor() {
    super();
    inject(NzModalRef).afterClose.subscribe(this.data.restoreFocus);
    effect(() => {
      if (
        this.request.formErrors().length &&
        !this.request.outcomeUnknown() &&
        !this.reason.errors
      ) {
        untracked(() => this.data.refresh('rejected'));
      }
    });
  }

  protected save() {
    const saved = () => this.closeAfterSave();
    if (this.request.outcomeUnknown()) this.request.resend(saved);
    else this.request.send(() => this.attempt.submit(this.form.getRawValue()), saved);
  }
}
