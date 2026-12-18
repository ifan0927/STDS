import { NzModalRef } from 'ng-zorro-antd/modal';

/**
 * Names an ng-zorro dialog for assistive technology: its title becomes
 * the accessible name of the element with role="dialog", which is also
 * marked modal. ng-zorro 22 gives that element neither aria-labelledby,
 * aria-label nor aria-modal, so a screen reader announced an unnamed
 * dialog. `title` is the plain text the dialog shows as its title.
 *
 * aria-label rather than aria-labelledby: the title element is rendered
 * by ng-zorro, after this runs, and has no id to point to. Called by the
 * templates that open dialogs (ConfirmDialog, DialogForm) right after
 * opening, so every dialog has a name and pages need not think of it.
 */
export function nameDialog(dialog: NzModalRef, title: string): void {
  const element = dialog.getElement();
  element.setAttribute('aria-label', title);
  element.setAttribute('aria-modal', 'true');
}
