import { HttpErrorResponse } from '@angular/common/http';
import { AbstractControl, FormGroup } from '@angular/forms';

import { RowList } from './row-list';
import { Problem } from '../api/generated/zod/stdsApi.schemas.zod';

/**
 * What a screen shows when a request fails. The backend writes the text
 * (ADR 0014); the frontend only decides where to put it.
 */
export interface ProblemMessage {
  /** For the person: the Problem's `title`, or a generic message. */
  message: string;
  /** Per-field messages; `field` is a JSON path such as `email` or `items[0].amount`. */
  fieldErrors: { field: string; message: string }[];
}

const unreachableMessage = '無法連線到伺服器，請確認網路後再試一次。';
const unexpectedMessage = '系統發生錯誤，請稍後再試。';

/** Turns any error from the generated client into a ProblemMessage. */
export function readProblem(error: unknown): ProblemMessage {
  if (!(error instanceof HttpErrorResponse)) {
    return { message: unexpectedMessage, fieldErrors: [] };
  }
  if (error.status === 0) {
    return { message: unreachableMessage, fieldErrors: [] };
  }
  const isProblem = error.headers.get('Content-Type')?.startsWith('application/problem+json');
  const problem = Problem.safeParse(error.error);
  if (!isProblem || !problem.success) {
    // Not from our backend (e.g. a proxy's HTML error page).
    return { message: unexpectedMessage, fieldErrors: [] };
  }
  const fieldErrors = (problem.data.errors ?? []).map(({ field, message }) => ({ field, message }));
  return { message: problem.data.title, fieldErrors };
}

// FormSubmission passes the same array to the frame. Preserve the title's
// second role when the set below merges it with a locked or unmatched error.
const titlesWithFieldErrors = new WeakSet<string[]>();

export function formAlerts(messages: string[], shown: ReadonlySet<string>): string[] {
  return shown.has(messages[0]) && !titlesWithFieldErrors.has(messages)
    ? messages.slice(1)
    : messages;
}

/**
 * Puts the field errors on the matching form controls as the `server`
 * error: every backend message for that field, in order. Angular drops it
 * when the person edits the field, because editing re-runs the control's
 * own validators.
 *
 * Returns distinct candidates for alerts above the form in first-occurrence order:
 * the Problem title first, then errors for unmatched or disabled controls
 * in backend order. Disabled controls cannot show their own errors.
 * Only a title that is not also a locked or unmatched error can be omitted
 * when shown under a field. The frames move
 * to the first field error, or to the alert when there are no field errors.
 */
export function showProblemOnForm(form: FormGroup, problem: ProblemMessage): string[] {
  const messages = new Set([problem.message]);
  let titleIsFieldError = false;
  // Collected first, so a field with several errors keeps them all, and a
  // second failed save replaces the first one's messages instead of adding.
  const messagesByControl = new Map<AbstractControl, string[]>();
  for (const { field, message } of problem.fieldErrors) {
    const item = /^([^.[\]]+(?:\.[^.[\]]+)*)\[(\d+)\]$/.exec(field);
    const list = item && form.get(item[1]);
    const control =
      item && list instanceof RowList
        ? list.submittedRow(Number(item[2]))
        : form.get(toControlPath(field));
    if (control?.enabled) {
      messagesByControl.set(control, [...(messagesByControl.get(control) ?? []), message]);
    } else {
      messages.add(message);
      if (message === problem.message) titleIsFieldError = true;
    }
  }
  for (const [control, messages] of messagesByControl) {
    // Touched first: setErrors announces the new status, and a form field
    // shows its error only for a control already touched or edited.
    control.markAsTouched();
    control.setErrors({ ...control.errors, server: messages });
  }
  const alerts = [...messages];
  if (titleIsFieldError) titlesWithFieldErrors.add(alerts);
  return alerts;
}

/**
 * The backend's messages that showProblemOnForm put on this control, or []
 * when there are none. Templates show them as the field's error tip:
 *
 *   <nz-form-control [nzErrorTip]="fieldErrorTip">
 *   <ng-template #fieldErrorTip let-control>
 *     <app-field-errors [control]="control" />
 *   </ng-template>
 *
 * nz-form-control passes its own control as `let-control`, so one template
 * serves every field of the form.
 */
export function serverErrors(control: AbstractControl): string[] {
  const messages: unknown = control.errors?.['server'];
  return Array.isArray(messages) ? messages.filter((m): m is string => typeof m === 'string') : [];
}

// The backend writes array items as `items[0].amount`; Angular finds the
// same control at `items.0.amount`.
function toControlPath(field: string): string {
  return field.replace(/\[(\d+)\]/g, '.$1');
}
