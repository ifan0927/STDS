import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';

import type { Facility } from '../../../api/generated/client/model';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { serverErrors } from '../../../core/problem';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';
import { FacilityWalkthrough } from '../facility-walkthrough';

@Component({
  selector: 'app-facility-rename-dialog',
  imports: [ReactiveFormsModule, NzFormModule, NzInputModule, DialogFormFrame],
  templateUrl: './facility-rename-dialog.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FacilityRenameDialog extends DialogFormContent<Facility, void> {
  private readonly api = inject(FacilityWalkthrough);
  protected readonly serverErrors = serverErrors;
  protected readonly form = new FormGroup({
    name: new FormControl(this.data.name, { nonNullable: true }),
  });
  protected readonly submission = new FormSubmission({
    record: signal(this.data.id),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  protected save() {
    this.submission.send(
      () => this.api.rename(this.data, this.form.controls.name.value),
      () => this.closeAfterSave(),
    );
  }
}
