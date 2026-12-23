import { ChangeDetectionStrategy, Component, ElementRef, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';

import type { Facility } from '../../../api/generated/client/model';
import { LeasingService } from '../../../api/generated/client';
import { RenameFacilityBody } from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { serverErrors } from '../../../core/problem';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';

const labels = { name: '名稱' };

@Component({
  selector: 'app-facility-rename-dialog',
  imports: [ReactiveFormsModule, NzFormModule, NzInputModule, DialogFormFrame],
  templateUrl: './facility-rename-dialog.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FacilityRenameDialog extends DialogFormContent<Facility, void> {
  private readonly api = inject(LeasingService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly serverErrors = serverErrors;
  protected readonly form = new FormGroup({
    name: new FormControl(this.data.name, { nonNullable: true }),
  });
  protected readonly checks = contractChecks(
    RenameFacilityBody,
    this.form.controls,
    labels,
    (name) => this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus(),
  );
  protected readonly submission = new FormSubmission({
    record: signal(this.data.id),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  protected save() {
    this.checks.save(() =>
      this.submission.send(
        () => this.api.renameFacility(this.data.id, this.form.getRawValue()),
        () => this.closeAfterSave(),
      ),
    );
  }
}
