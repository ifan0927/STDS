import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  contentChild,
  Directive,
  inject,
  input,
  output,
  TemplateRef,
} from '@angular/core';
import { FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';

import { saveFeedback } from '../../core/save-feedback';
import { common } from '../../core/shared-text';
import { FormSubmission } from '../../core/form-submission';
import { Panel } from '../panel/panel';

/** Fields rendered with the form's injector so formControlName finds the group. */
@Directive({ selector: '[appFormFields]' })
export class FormFields {
  readonly template = inject(TemplateRef);
}

/** Place before each group of fields in a multi-section form. */
@Component({
  selector: 'app-form-section',
  template: '<h2><ng-content /></h2>',
  styles: 'h2 { margin: 0 0 16px; font-size: 16px; font-weight: 500; }',
})
export class FormSection {}

/**
 * One panel and one save inside the page frame (PageFrame and PageBody).
 * Import FormPage and FormFields and put everything
 * inside one *appFormFields slot. Use [formActions] for actions after the list link.
 * Import ReactiveFormsModule on the page: without it formControlName is
 * just an attribute, even though the frame binds the group. Import
 * NzFormModule and NzInputModule for form items and inputs, FormSection
 * for headings and NzGridModule for two columns (24px gutter, 12 spans each).
 *
 * FormSubmission owns locking and resending. Pass recovery with the
 * record-specific explanation and success continuation for creates,
 * or null for forms that cannot have an unknown outcome.
 */
@Component({
  selector: 'app-form-page',
  imports: [
    NgTemplateOutlet,
    ReactiveFormsModule,
    RouterLink,
    NzAlertModule,
    NzButtonModule,
    NzFlexModule,
    NzFormModule,
    Panel,
  ],
  templateUrl: './form-page-frame.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FormPage<Result> {
  protected readonly common = common;

  readonly form = input.required<FormGroup>();
  readonly submission =
    input.required<
      Pick<FormSubmission<Result>, 'saving' | 'formErrors' | 'outcomeUnknown' | 'resend'>
    >();
  protected readonly alerts = saveFeedback(this.submission);
  readonly canSave = input.required<boolean>();
  readonly saveDisabled = input(false);
  readonly returnTo = input<{ label: string; query: Record<string, string> }>();
  readonly listLink = input.required<string>();
  readonly columns = input<1 | 2>(1);
  readonly recovery = input.required<{
    heading?: string;
    description: string;
    saved: (result: Result) => void;
  } | null>();
  readonly save = output();

  protected readonly fields = contentChild.required(FormFields);
}
