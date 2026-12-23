import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzSelectModule } from 'ng-zorro-antd/select';

import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { savedMessage } from '../../../core/saved-message';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Creation, FacilityWalkthrough, refusals } from '../facility-walkthrough';

const description =
  '這項設施可能已新增。請以相同內容重新送出，或回到清單確認。重新送出不會重複新增。';

@Component({
  selector: 'app-facility-create-page',
  imports: [
    ReactiveFormsModule,
    NzFormModule,
    NzInputModule,
    NzSelectModule,
    FormFields,
    FormPage,
    PageBody,
    PageFrame,
  ],
  templateUrl: './facility-create-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FacilityCreatePage {
  private readonly api = inject(FacilityWalkthrough);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  protected readonly serverErrors = serverErrors;
  protected readonly form = new FormGroup({
    category: new FormControl<Creation['category']>(null),
    name: new FormControl('', { nonNullable: true }),
  });
  private readonly creation = new IdempotentSubmission(
    (body: Creation, key: string) => this.api.create(body, key),
    { refusals },
  );
  protected readonly submission = new FormSubmission({
    record: signal(undefined),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
    idempotent: this.creation,
  });
  protected readonly recovery = {
    description,
    saved: () => {
      this.message.success(savedMessage);
      void this.router.navigate(['/facilities'], { queryParams: { walkthrough: 1 } });
    },
  };

  protected save() {
    this.submission.send(() => this.creation.submit(this.form.getRawValue()), this.recovery.saved);
  }
}
