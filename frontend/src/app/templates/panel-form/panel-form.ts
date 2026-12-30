import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, contentChild, input, output } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';

import { saveFeedback } from '../../core/save-feedback';
import { common } from '../../core/shared-text';
import { FormFields } from '../form-page/form-page-frame';
import { PanelSubmission } from './panel-submission';

/** Place inside app-panel. Project the page's fields with *appFormFields. */
@Component({
  selector: 'app-panel-form',
  imports: [
    NgTemplateOutlet,
    ReactiveFormsModule,
    NzAlertModule,
    NzButtonModule,
    NzFlexModule,
    NzFormModule,
  ],
  templateUrl: './panel-form.html',
  host: { '(window:beforeunload)': 'beforeUnload($event)' },
})
export class PanelForm<Result, Reloaded> {
  readonly panel = input.required<PanelSubmission<Result, Reloaded>>();
  readonly saveLabel = input.required<string>();
  readonly save = output();
  protected readonly common = common;
  protected readonly fields = contentChild.required(FormFields);
  protected readonly submission = computed(() => this.panel().submission);
  protected readonly alerts = saveFeedback(this.submission);

  protected beforeUnload(event: BeforeUnloadEvent): void {
    if (this.submission().outcomeUnknown()) event.preventDefault();
  }
}
