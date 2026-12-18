import { DestroyRef, inject, Injectable, Type } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NZ_MODAL_DATA, NzModalRef, NzModalService } from 'ng-zorro-antd/modal';

import { escapeHtml } from '../../core/escape-html';
import { nameDialog } from '../dialog-name/dialog-name';

/** How a dialog form ended: only a save closes it with one. */
interface Saved<Result> {
  result: Result;
}

/**
 * What a dialog form's content component extends: the data the page
 * opened it with, and the way to close it after a save. Its template is
 * an `app-dialog-form` (DialogFormFrame) around the fields.
 */
export abstract class DialogFormContent<Data, Result> {
  /** What the page passed to DialogForm.open, e.g. the list row's record. */
  protected readonly data: Data = inject(NZ_MODAL_DATA);
  private readonly dialog: NzModalRef<unknown, Saved<Result>> = inject(NzModalRef);

  /**
   * Closes the dialog after the save succeeded; the page's `saved` then
   * gets `result`. FormSubmission.send's success callback calls it. Once
   * the dialog is closing (取消, Esc, the page went) it does nothing: the
   * person left, so the page does not continue.
   */
  protected closeAfterSave(result: Result): void {
    this.dialog.close({ result });
  }
}

/** What one dialog form shows and what the page does after it saved. */
export interface DialogFormOptions<Data, Result> {
  /** The action and the object, with a full-width colon: `指派角色：${name}`. */
  title: `${string}：${string}`;
  /** The content: a component that extends DialogFormContent<Data, Result>. */
  content: Type<DialogFormContent<Data, Result>>;
  /** What the content gets as `data`, e.g. the list row's record. */
  data: Data;
  /**
   * The page's continuation after a save: the short message and what to
   * reload (feedback.md), e.g. `message.success('已儲存')` and the list's
   * reload(). Not called when the dialog closes without a save.
   */
  saved: (result: Result) => void;
}

/**
 * Opens a small form in a dialog (feedback.md, "Page, dialog or drawer":
 * at most four fields that change an existing record, and the person
 * returns to exactly where they were). Provide it on the page, which also
 * imports NzModalModule (that is where NzModalService comes from):
 *
 *   @Component({ imports: [NzModalModule, ...], providers: [DialogForm], ... })
 *   export class ThingListPage {
 *     private readonly dialogForm = inject(DialogForm);
 *
 *     protected editNote(thing: Thing): void {
 *       this.dialogForm.open({
 *         title: `改備註：${thing.name}`,
 *         content: ThingNoteDialog,
 *         data: thing,
 *         saved: () => {
 *           this.message.success('已儲存');
 *           this.things.reload();
 *         },
 *       });
 *     }
 *   }
 *
 *   export class ThingNoteDialog extends DialogFormContent<Thing, Thing> {
 *     protected readonly submission = new FormSubmission({
 *       record: signal(this.data.id), form: this.form, canSave: ..., applyEditable: ...,
 *     });
 *
 *     protected save(): void {
 *       const body = this.form.getRawValue();
 *       this.submission.send(
 *         () => this.api.updateNote(this.data.id, body),
 *         (thing) => this.closeAfterSave(thing),
 *       );
 *     }
 *   }
 *
 *   <app-dialog-form [submission]="submission" [canSave]="canSave" (save)="save()">
 *     <form nz-form nzLayout="vertical" [formGroup]="form" (ngSubmit)="save()">…</form>
 *   </app-dialog-form>
 *
 * The rules:
 *
 * - ng-zorro's dialog with its default width (520); corners and the
 *   dimming behind come from the theme. The title names the action and
 *   the object, and shows exactly as given (escapeHtml: ng-zorro renders
 *   a string title as HTML, and a name may hold `<` or `&`). The title is
 *   also the dialog's accessible name, and it is marked modal (nameDialog).
 * - Sending goes through the content's FormSubmission, whose record is
 *   the dialog's record for its whole life; so every FormSubmission rule
 *   holds: locked while saving, unlocked before the field errors, one
 *   request at a time.
 * - The dialog stays open until the save succeeds: errors go under their
 *   field or into the alert area at the top (DialogFormFrame). On success
 *   it closes, then the page's `saved` runs.
 * - A click on the dimmed page does not close it: the person would lose
 *   what they changed by a stray click. 取消, the close button and Esc do.
 * - Closing cancels a request in flight: the content, and its
 *   FormSubmission with it, is destroyed once the dialog has closed (after
 *   ng-zorro's closing animation). An answer that still arrives while it
 *   closes is dropped: closeAfterSave does nothing then. (The backend may
 *   still carry out a cancelled request; only its answer is dropped.)
 * - Provided on the page, it lives as long as the page: when the page
 *   goes, an open dialog closes (and so cancels its request), and `saved`
 *   no longer runs.
 */
@Injectable()
export class DialogForm {
  private readonly modal = inject(NzModalService);
  private readonly destroyRef = inject(DestroyRef);

  open<Data, Result>(options: DialogFormOptions<Data, Result>): void {
    const dialog = this.modal.create<DialogFormContent<Data, Result>, Data, Saved<Result>>({
      // ng-zorro renders a string title as HTML; a name must show as written.
      nzTitle: escapeHtml(options.title),
      nzContent: options.content,
      nzData: options.data,
      nzMaskClosable: false,
    });
    nameDialog(dialog, options.title);
    // A dialog left open after its page has gone would save for nothing.
    const closeWithPage = this.destroyRef.onDestroy(() => dialog.destroy());
    dialog.afterClose.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((saved) => {
      closeWithPage();
      if (saved !== undefined) {
        options.saved(saved.result);
      }
    });
  }
}
