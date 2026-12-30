import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  Signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzModalModule, NzModalRef } from 'ng-zorro-antd/modal';
import { map } from 'rxjs';

import { saveFeedback } from '../../core/save-feedback';
import { common } from '../../core/shared-text';
import { ViewState } from '../../core/view-state';
import { ViewStateDisplay } from '../view-state/view-state';

/** What the frame shows of the content's FormSubmission. */
export interface DialogFormSubmission {
  readonly saving: Signal<boolean>;
  readonly formErrors: Signal<string[]>;
}

/**
 * The body and footer of a dialog form (DialogForm): the content
 * component's template is this element around its `<form>`.
 *
 * - Body: the alert area at the top, one error alert per message of the
 *   last failed save (`submission.formErrors()`), then the fields; 16px
 *   apart. Field errors stay under their field (nzErrorTip).
 * - `state`: what the dialog itself loads (e.g. the options of a field),
 *   from viewStateFor. While it is not ready the body shows it, the same
 *   way pages do (app-view-state), in place of the alerts and the fields.
 * - Footer, in ng-zorro's order and alignment: `取消`, then `儲存`, which
 *   shows loading and is disabled while saving and appears only when the
 *   backend allows saving and the body is ready. Without `canSave` there
 *   is nothing to cancel, so the one button says `關閉`.
 */
@Component({
  selector: 'app-dialog-form',
  imports: [NzAlertModule, NzButtonModule, NzModalModule, ViewStateDisplay],
  templateUrl: './dialog-form-frame.html',
  styleUrl: './dialog-form-frame.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DialogFormFrame {
  protected readonly common = common;

  readonly submission = input.required<DialogFormSubmission>();
  private readonly dialog = inject(NzModalRef);
  private readonly opened = toSignal(this.dialog.afterOpen.pipe(map(() => true)), {
    initialValue: false,
  });
  protected readonly alerts = saveFeedback(this.submission, this.opened);
  /** Whether the backend allows saving; without it the dialog only shows. */
  readonly canSave = input.required<boolean>();
  readonly saveLabel = input<string>();
  readonly danger = input(false);
  readonly state = input<ViewState>({ kind: 'ready' });
  /** 儲存 was pressed; the content sends through its FormSubmission. */
  readonly save = output();

  protected readonly ready = computed(() => this.state().kind === 'ready');

  // As Esc and the close button do, so DialogForm sees the dialog start to close.
  protected close(): void {
    void this.dialog.triggerCancel();
  }
}
