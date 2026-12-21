import { DestroyRef, inject, Injectable, Type } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NZ_MODAL_DATA, NzModalRef, NzModalService, NzModalState } from 'ng-zorro-antd/modal';

import { escapeHtml } from '../../core/escape-html';
import { FormSubmission } from '../../core/form-submission';
import { nameDialog } from '../dialog-name/dialog-name';

/** How a dialog form ended: only a save closes it with one. */
interface Saved<Result> {
  result: Result;
}

/**
 * What a dialog form's content component extends: the data the page
 * opened it with, and the way to close it after a save. Its template is
 * an `app-dialog-form` (DialogFormFrame) around the fields, and it sends
 * through its `submission`.
 */
export abstract class DialogFormContent<Data, Result> {
  /** What the page passed to DialogForm.open, e.g. the id of the record to load. */
  protected readonly data: Data = inject(NZ_MODAL_DATA);
  /**
   * The content's FormSubmission, which sends its form. DialogForm
   * abandons it the moment the dialog starts to close (see DialogForm).
   */
  protected abstract readonly submission: Pick<FormSubmission, 'abandon'>;
  private readonly dialog: NzModalRef<unknown, Saved<Result>> = inject(NzModalRef);

  /**
   * For DialogForm only, the moment its dialog starts to close: the
   * content stops sending, and drops the answer of a request in flight.
   */
  static stopSending<Data, Result>(content: DialogFormContent<Data, Result>): void {
    content.submission.abandon();
  }

  /**
   * Closes the dialog after the save succeeded; the page's `saved` then
   * gets `result`. FormSubmission.send's success callback calls it. Once
   * the dialog is closing (取消, Esc, the close button, the page went) it
   * does nothing: the person left, so the page does not continue.
   */
  protected closeAfterSave(result: Result): void {
    if (this.dialog.getState() !== NzModalState.OPEN) {
      return;
    }
    this.dialog.close({ result });
  }
}

/** What one dialog form shows and what the page does after it saved. */
export interface DialogFormOptions<Data, Result> {
  /** The action and the object, with a full-width colon: `指派角色：${name}`. */
  title: `${string}：${string}`;
  /** The content: a component that extends DialogFormContent<Data, Result>. */
  content: Type<DialogFormContent<Data, Result>>;
  /**
   * What the content gets as `data`, e.g. the record's id. A content that
   * saves a whole set (PUT) loads the record itself, so it never starts
   * from a list row that is out of date.
   */
  data: Data;
  /**
   * The page's continuation after a save: the short message and what to
   * reload (feedback.md), e.g. `message.success(savedMessage)` and the list's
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
 *   import { savedMessage } from '../../../core/saved-message';
 *
 *   function editNoteTitle(name: string) {
 *     return `改備註：${name}` as const;
 *   }
 *
 *   @Component({ imports: [NzModalModule], providers: [DialogForm] })
 *   export class ThingListPage {
 *     private readonly dialogForm = inject(DialogForm);
 *
 *     protected editNote(thing: Thing): void {
 *       this.dialogForm.open({
 *         title: editNoteTitle(thing.name),
 *         content: ThingNoteDialog,
 *         data: thing,
 *         saved: () => {
 *           this.message.success(savedMessage);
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
 * - Closing cancels a request in flight the moment it starts (取消, Esc,
 *   the close button, the page went): the content's FormSubmission is
 *   abandoned then, not only destroyed after ng-zorro's closing
 *   animation, so no answer, success or refusal, reaches the closing
 *   dialog: no error appears and the fields stay as they were. (The
 *   backend may still carry out a cancelled request; only its answer is
 *   dropped.) closeAfterSave also checks that the dialog is still open.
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
      // Esc, the close button and the frame's 取消 (triggerCancel) come
      // here as the dialog starts to close; returning nothing lets it close.
      nzOnCancel: (content) => DialogFormContent.stopSending(content),
    });
    nameDialog(dialog, options.title);
    // A dialog left open after its page has gone would save for nothing.
    const closeWithPage = this.destroyRef.onDestroy(() => {
      const content = dialog.getContentComponent();
      if (content) {
        DialogFormContent.stopSending(content);
      }
      dialog.destroy();
    });
    dialog.afterClose.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((saved) => {
      closeWithPage();
      if (saved !== undefined) {
        options.saved(saved.result);
      }
    });
  }
}
