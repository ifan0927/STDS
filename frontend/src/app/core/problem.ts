import { HttpErrorResponse } from '@angular/common/http';
import { AbstractControl, FormGroup } from '@angular/forms';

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

/**
 * Puts each field error on the matching form control as the `server` error,
 * holding the backend's message. Angular drops it when the person edits the
 * field, because editing re-runs the control's own validators.
 *
 * Returns the messages to show above the form: the Problem's message, then
 * any field error that matches no control, so no message is ever lost.
 */
export function showProblemOnForm(form: FormGroup, problem: ProblemMessage): string[] {
  const unmatched: string[] = [];
  for (const { field, message } of problem.fieldErrors) {
    const control = form.get(toControlPath(field));
    if (control) {
      control.setErrors({ ...control.errors, server: message });
      control.markAsTouched();
    } else {
      unmatched.push(message);
    }
  }
  return [problem.message, ...unmatched];
}

/**
 * The backend's message that showProblemOnForm put on this control, or ''
 * when there is none. Templates show it as the field's error:
 * `<nz-form-control [nzErrorTip]="serverError(form.controls.email)">`.
 */
export function serverError(control: AbstractControl): string {
  const message: unknown = control.errors?.['server'];
  return typeof message === 'string' ? message : '';
}

// The backend writes array items as `items[0].amount`; Angular finds the
// same control at `items.0.amount`.
function toControlPath(field: string): string {
  return field.replace(/\[(\d+)\]/g, '.$1');
}
