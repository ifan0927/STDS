import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import { computed, inject, signal } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { Problem } from '../api/generated/zod/stdsApi.schemas.zod';
import { CreateDestination, CreateReminder } from './create-reminder';
import { readProblem } from './problem';

/** One attempt: exactly what was sent, and its Idempotency-Key. */
interface Attempt<Body> {
  body: Body;
  key: string;
  sentAt: string;
}

/**
 * Sends form submissions with an Idempotency-Key (ADR 0010).
 * Only non-create actions such as voiding a receipt pass null as the
 * destination. They have no post-login reminder because its text names a create.
 *
 * Create one per form, with the request that takes the key:
 *
 *   private readonly creation = new IdempotentSubmission(
 *     { name: pageNames.createUser, listName: pageNames.users, list: '/users' },
 *     (body: UserDetails, key: string) => this.api.createUser(body, { 'Idempotency-Key': key }),
 *   );
 *
 * The rule: a submission whose outcome is unknown is resolved before
 * anything else is sent. When the backend gives no definite answer (see
 * outcomeIsUnknown) the record may or may not exist. Sending changed
 * content with the same key would fail as `platform.idempotency_key_reused`
 * forever; sending it with a new key could record it twice (for money, pay
 * twice). So the attempt is kept, `outcomeUnknown` turns true, the form
 * must stay read-only, and the only way on is resend(): the same body with
 * the same key, for which the backend returns the saved result if the
 * first attempt went through. Or the person leaves to check the list.
 *
 * A success or a definite refusal ends recovery. After a refusal the
 * person may correct the form and submit with a new key. This says
 * nothing about an earlier request that has yet to reach the backend.
 */
export class IdempotentSubmission<Body, Result> {
  private readonly unresolved = signal<Attempt<Body> | null>(null);

  /** True while the last attempt may or may not have been saved. */
  readonly outcomeUnknown = computed(() => this.unresolved() !== null);

  private readonly reminder = inject(CreateReminder);

  /**
   * @param destination Post-login reminder destination for creates. Pass null
   * only for non-create actions such as voiding a receipt, since the reminder
   * describes a create.
   */
  constructor(
    private readonly destination: CreateDestination | null,
    private readonly send: (body: Body, key: string) => Observable<Result>,
  ) {}

  /** Sends `body` as a new submission, with a new key. */
  submit(body: Body): Observable<Result> {
    if (this.unresolved()) {
      throw new Error('The last submission may have been saved: resend it first.');
    }
    // A copy, so a later change to the caller's object cannot change a resend.
    return this.attempt(
      { body: structuredClone(body), key: crypto.randomUUID(), sentAt: new Date().toISOString() },
      false,
    );
  }

  /** Sends the attempt whose outcome is unknown again, unchanged. */
  resend(): Observable<Result> {
    const attempt = this.unresolved();
    if (!attempt) {
      throw new Error('No submission is waiting to be resent.');
    }
    return this.attempt(attempt, true);
  }

  /**
   * Forgets the attempt whose outcome is unknown, as leaving the page
   * does: the next submit() is a new submission with a new key, and the
   * person checks the list for the forgotten one. For a form that moves to
   * another record (FormSubmission). Cancel the attempt's request first: an
   * answer that still arrives would keep it again.
   */
  forget(): void {
    this.unresolved.set(null);
  }

  private attempt(attempt: Attempt<Body>, isResend: boolean): Observable<Result> {
    return this.send(attempt.body, attempt.key).pipe(
      tap({
        next: () => this.unresolved.set(null),
        error: (error: unknown) => {
          if (
            isResend &&
            this.destination &&
            error instanceof HttpErrorResponse &&
            error.status === HttpStatusCode.Unauthorized
          ) {
            this.reminder.remember(this.destination, attempt.sentAt);
          }
          this.unresolved.set(outcomeIsUnknown(error, isResend) ? attempt : null);
        },
      }),
    );
  }
}

/**
 * The reason a form gives while the outcome is unknown, for a 403 to a
 * resend. Such a 403 settles nothing: it refuses the resend, not the first
 * attempt, because the backend checks permission before it looks up the
 * key (ADR 0010). So nothing tells whether the first attempt was saved,
 * and the person has to check the list.
 */
export const resendForbiddenMessage =
  '目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。';

/**
 * Why the outcome is still unknown after `error`, for the warning above
 * the locked form: the backend's message (readProblem), or
 * resendForbiddenMessage for a 403. A 403 leaves the outcome unknown only
 * on a resend; to a first attempt it is a definite refusal (see
 * outcomeIsUnknown), shown like every other.
 */
export function outcomeUnknownReason(error: unknown): string {
  const forbidden = error instanceof HttpErrorResponse && error.status === HttpStatusCode.Forbidden;
  return forbidden ? resendForbiddenMessage : readProblem(error).message;
}

// The three business error kinds that can carry operationRefused (ADR 0034).
const useCaseRefusalStatuses: ReadonlySet<number> = new Set([
  HttpStatusCode.NotFound,
  HttpStatusCode.Conflict,
  HttpStatusCode.UnprocessableEntity,
]);

/**
 * A first attempt uses a fresh key. Any 4xx except an in-progress
 * response settles it. A missing response or a server error does not.
 *
 * On a resend only a matching Problem explicitly marked by the backend
 * settles a failure. A proxy, contract check or permission check can
 * refuse the request before the key lookup. Error codes cannot tell
 * where the refusal came from (ADR 0034).
 */
function outcomeIsUnknown(error: unknown, isResend: boolean): boolean {
  if (!(error instanceof HttpErrorResponse)) {
    return true;
  }
  const problem = Problem.safeParse(error.error).data;
  if (!isResend) {
    const isClientError = error.status >= 400 && error.status < 500;
    return !isClientError || problem?.code === 'platform.idempotency_in_progress';
  }
  const refusedByTheUseCase =
    useCaseRefusalStatuses.has(error.status) &&
    problem?.status === error.status &&
    problem.operationRefused === true;
  return !refusedByTheUseCase;
}
