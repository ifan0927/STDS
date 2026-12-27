import { ChangeDetectionStrategy, Component, ElementRef, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzSelectModule } from 'ng-zorro-antd/select';

import { pageNames } from '../../../core/shared-text';
import type { NewFacility } from '../../../api/generated/client/model';
import { LeasingService } from '../../../api/generated/client';
import { CreateFacilityBody } from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { savedMessage } from '../../../core/saved-message';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';

import { categories } from '../facility-labels';

const description = '設施可能已新增。請以相同內容重新送出，或回到清單確認。';

const labels = { category: '類別', name: '名稱' };

@Component({
  selector: 'app-facility-create-page',
  imports: [
    FieldErrors,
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
  protected readonly pageNames = pageNames;

  protected readonly categories = categories;
  private readonly api = inject(LeasingService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  protected readonly form = new FormGroup({
    category: new FormControl<NewFacility['category'] | null>(null),
    name: new FormControl('', { nonNullable: true }),
  });
  protected readonly checks = contractChecks(
    CreateFacilityBody,
    this.form.controls,
    labels,
    (name) => this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus(),
  );
  private readonly creation = new IdempotentSubmission(
    { name: pageNames.createFacility, listName: pageNames.facilities, list: '/facilities' },
    (body: NewFacility, key: string) => this.api.createFacility(body, { 'Idempotency-Key': key }),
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
      void this.router.navigate(['/facilities'], { queryParamsHandling: 'preserve' });
    },
  };

  protected save() {
    this.checks.save(() => {
      const { category, name } = this.form.getRawValue();
      if (category !== null) {
        this.submission.send(() => this.creation.submit({ category, name }), this.recovery.saved);
      }
    });
  }
}
