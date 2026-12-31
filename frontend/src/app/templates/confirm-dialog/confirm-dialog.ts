import { DestroyRef, inject, Injectable } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalService } from 'ng-zorro-antd/modal';
import { Observable } from 'rxjs';

import { common } from '../../core/shared-text';
import { escapeHtml } from '../../core/escape-html';
import { readProblem } from '../../core/problem';
import { nameDialog } from '../dialog-name/dialog-name';

/**
 * What one confirmation asks and does. The texts follow feedback.md
 * ("Confirming") and zh-tw-copy.md; their types catch the usual slips.
 * `Verb` is the OK text as written, so the compiler can refuse `確定` and
 * the empty text. It is inferred from `verb`: let it be. Naming the type
 * argument as a wide type (`ConfirmDialogOptions<string>`, or a variable
 * typed `string`) turns that check off; that is misuse, not a gap to
 * close at run time.
 */
export interface ConfirmDialogOptions<Verb extends string> {
  /**
   * A question naming the object, ending in a full-width question mark:
   * `確定要停用 ${name} 嗎？`, `是否停用 ${name}？`.
   */
  question: `${string}？`;
  /** The consequence, in one sentence: `停用後此人會立即被登出。`. */
  consequence: `${string}。`;
  /**
   * The OK button's text: the action's verb (`停用`), never `確定`, and
   * never empty (ng-zorro would show its own OK text). Cancel is always `取消`.
   */
  verb: Verb extends '確定' | '' ? never : Verb;
  /**
   * Use red only for irreversible actions or those that immediately affect others.
   * Reversible deactivation of a facility or room uses false.
   */
  destructive: boolean;
  /** The request, sent only when the person presses OK. */
  request: () => Observable<unknown>;
  /** The short message after it succeeded: `已停用 ${name}`. */
  success: `已${string}`;
  /** What the page does after the success message, e.g. reload its list. */
  done: () => void;
}

/**
 * Asks before a row or record action, then runs it and shows its answer:
 * the one way every confirmation looks and behaves, so pages only say
 * what to ask and what to send. Provide it on the page, which also
 * imports NzModalModule (that is where NzModalService comes from):
 *
 *   const deactivateConsequence = '停用後此人會立即被登出。';
 *
 *   function deactivateQuestion(name: string) {
 *     return `確定要停用 ${name} 嗎？` as const;
 *   }
 *
 *   function deactivateSuccess(name: string) {
 *     return `已停用 ${name}` as const;
 *   }
 *
 *   @Component({ imports: [NzModalModule], providers: [ConfirmDialog] })
 *   export class ThingListPage {
 *     private readonly confirmDialog = inject(ConfirmDialog);
 *
 *     protected confirmDeactivate(thing: Thing): void {
 *       this.confirmDialog.open({
 *         question: deactivateQuestion(thing.name),
 *         consequence: deactivateConsequence,
 *         verb: common.deactivate,
 *         destructive: true,
 *         request: () => this.api.deactivateThing(thing.id),
 *         success: deactivateSuccess(thing.name),
 *         done: () => this.things.reload(),
 *       });
 *     }
 *   }
 *
 * The rules:
 *
 * - The dialog is ng-zorro's confirm with its default width; cancel reads
 *   `取消` on every screen, so it is not an option.
 * - Nothing is sent until OK. Cancel, the close button and Esc send
 *   nothing: `request` is not even called, so it may do work of its own.
 * - The dialog closes as soon as OK is pressed; the list behind it is what
 *   shows the result.
 * - Success: the page's short message (NzMessageService.success), then
 *   `done`. Failure: the backend's message (NzMessageService.error with
 *   readProblem). There is no form to put it on, and a dialog that only
 *   says something failed is one interruption too many (feedback.md).
 * - The dialog's accessible name is the question, and it is marked modal
 *   (nameDialog).
 * - Every text shows exactly as given (escapeHtml): ng-zorro renders a
 *   string title, content or message as HTML, and a name or the backend's
 *   text may hold `<` or `&`.
 * - Provided on the page, it lives as long as the page (its DestroyRef is
 *   the page's). When the page goes, an open dialog closes and a request
 *   in flight is cancelled: its answer would show a message and reload a
 *   list that is no longer on screen. (The backend may still carry out a
 *   cancelled request; only its answer is dropped.)
 */
@Injectable()
export class ConfirmDialog {
  private readonly modal = inject(NzModalService);
  private readonly message = inject(NzMessageService);
  private readonly destroyRef = inject(DestroyRef);

  open<Verb extends string>(options: ConfirmDialogOptions<Verb>): void {
    this.ask(options, () => this.run(options));
  }

  /** For panels that handle validation, submission and feedback themselves. */
  ask<Verb extends string>(
    options: Pick<ConfirmDialogOptions<Verb>, 'question' | 'consequence' | 'verb' | 'destructive'>,
    confirmed: () => void,
    cancelled?: () => void,
  ): void {
    const dialog = this.modal.confirm({
      // ng-zorro renders these two as HTML; names must show as written.
      nzTitle: escapeHtml(options.question),
      nzContent: escapeHtml(options.consequence),
      nzOkText: options.verb,
      nzOkDanger: options.destructive,
      nzCancelText: common.cancel,
      // Returns nothing, so the dialog closes at once (see the class).
      nzOnOk: confirmed,
      ...(cancelled && { nzOnCancel: cancelled }),
    });
    nameDialog(dialog, options.question);
    // A dialog left open after its page has gone would send for nothing.
    const closeWithPage = this.destroyRef.onDestroy(() => dialog.destroy());
    dialog.afterClose.subscribe(() => closeWithPage());
  }

  private run<Verb extends string>(options: ConfirmDialogOptions<Verb>): void {
    options
      .request()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.message.success(escapeHtml(options.success));
          options.done();
        },
        error: (error: unknown) => this.message.error(escapeHtml(readProblem(error).message)),
      });
  }
}
