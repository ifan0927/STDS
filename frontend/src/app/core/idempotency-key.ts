import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import { computed, signal } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { Problem } from '../api/generated/zod/stdsApi.schemas.zod';
import { readProblem } from './problem';

/** One attempt: exactly what was sent, and its Idempotency-Key. */
interface Attempt<Body> {
  body: Body;
  key: string;
}

/**
 * The codes a create use case itself returns when it refuses, taken from
 * the backend's domain codes that use case can return (its validation and
 * its store's conflicts). Only these, on a resend, prove that the earlier
 * attempt saved nothing; see outcomeIsUnknown.
 */
export interface UseCaseRefusals {
  refusals: readonly string[];
}

/**
 * Sends a create form's submissions with an Idempotency-Key (ADR 0010).
 * Create one per form, with the request that takes the key and the codes
 * its use case refuses with:
 *
 *   private readonly creation = new IdempotentSubmission(
 *     (body: UserDetails, key: string) => this.api.createUser(body, { 'Idempotency-Key': key }),
 *     { refusals: createUserRefusals },
 *   );
 *
 * A form that copies this must list its own use case's refusal codes,
 * taken from the backend's domain codes that use case can return (not the
 * platform's codes, which are answered outside the use case). A code left
 * out only keeps a resend's outcome unknown; a code listed wrongly could
 * let a record be created twice.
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
 * A definite answer ends that: on success the record exists; on a
 * refusal that outcomeIsUnknown counts as definite, nothing was saved (the
 * backend keeps only successes), so the person may correct the form and
 * the next submit() uses a new key.
 */
export class IdempotentSubmission<Body, Result> {
  private readonly unresolved = signal<Attempt<Body> | null>(null);
  private readonly refusals: ReadonlySet<string>;

  /** True while the last attempt may or may not have been saved. */
  readonly outcomeUnknown = computed(() => this.unresolved() !== null);

  constructor(
    private readonly send: (body: Body, key: string) => Observable<Result>,
    { refusals }: UseCaseRefusals,
  ) {
    this.refusals = new Set(refusals);
  }

  /** Sends `body` as a new submission, with a new key. */
  submit(body: Body): Observable<Result> {
    if (this.unresolved()) {
      throw new Error('The last submission may have been saved: resend it first.');
    }
    // A copy, so a later change to the caller's object cannot change a resend.
    return this.attempt({ body: structuredClone(body), key: crypto.randomUUID() }, false);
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
        error: (error: unknown) =>
          this.unresolved.set(outcomeIsUnknown(error, isResend, this.refusals) ? attempt : null),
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

/**
 * The statuses of a use case's refusals (domain.Kind in the backend:
 * invalid 422, not found 404, conflict 409). Only these can say that the
 * use case ran and refused; 401 and 403 come before the key lookup.
 */
const useCaseRefusalStatuses: ReadonlySet<number> = new Set([
  HttpStatusCode.NotFound,
  HttpStatusCode.Conflict,
  HttpStatusCode.UnprocessableEntity,
]);

/**
 * Whether a failed request leaves it unknown if the backend saved it.
 * ADR 0010 fixes the backend's order: login check, permission check, then,
 * in one transaction, lock the key, look up a saved result, run the use
 * case; only successes are saved. `refusals` are the codes the form's use
 * case itself refuses with (UseCaseRefusals).
 *
 * | Answer                                       | First attempt | Resend    |
 * | -------------------------------------------- | ------------- | --------- |
 * | no response (status 0)                       | unknown       | unknown   |
 * | not an HttpErrorResponse                     | unknown       | unknown   |
 * | 5xx                                          | unknown       | unknown   |
 * | 409 `platform.idempotency_in_progress`       | unknown       | unknown   |
 * | 404/409/422 Problem, matching `status`,      | not saved     | not saved |
 * |   code in `refusals`                         |               |           |
 * | any other 4xx (including a Problem with a    | not saved     | unknown   |
 * |   code not in `refusals`, or whose `status`  |               |           |
 * |   differs from the HTTP status)              |               |           |
 *
 * Why each row:
 * - No response: the network dropped or the request was cut off; the
 *   backend may have received it and saved.
 * - Not an HTTP response (e.g. an answer that could not be read): the
 *   request may have gone through.
 * - 5xx: a proxy or gateway may give up (502/503/504) while the backend
 *   goes on and saves; a 500 says something failed, not that nothing was
 *   saved.
 * - In progress: an attempt with this key is still running and may yet be
 *   saved.
 * - First attempt, any other 4xx: the key is new, so there is no earlier
 *   attempt, and a refusal (from the backend, or from a proxy before it)
 *   means this one saved nothing.
 * - Resend, a use-case refusal: a 404, 409 or 422 whose body is a Problem
 *   with the same `status` and a code in `refusals` comes from the use
 *   case, which runs only after the key lookup found no saved result. So
 *   the earlier attempt saved nothing. The codes are an allowlist: a
 *   denylist of the codes answered outside the use case cannot catch a
 *   code it has never seen, such as a proxy's 409 `gateway.conflict` sent
 *   before the request reaches the backend.
 * - Resend, any other 4xx: it does not prove the lookup ran. 401 and 403
 *   come before it; `platform.idempotency_key_reused` means a result is
 *   saved under the key; the contract validator (`invalid_request`) and the
 *   router (`route_not_found`) answer outside the use case, and the contract
 *   may have changed since the earlier attempt (a deploy); a proxy's 409 or
 *   429, an unreadable body, or a Problem whose `status` does not match the
 *   response may not come from the backend at all. (After a 401 the
 *   interceptor loads /login, which drops this state: the person has to
 *   check the list.)
 */
function outcomeIsUnknown(
  error: unknown,
  isResend: boolean,
  refusals: ReadonlySet<string>,
): boolean {
  if (!(error instanceof HttpErrorResponse)) {
    return true;
  }
  const isClientError = error.status >= 400 && error.status < 500;
  const problem = Problem.safeParse(error.error).data;
  if (!isClientError || problem?.code === 'platform.idempotency_in_progress') {
    return true;
  }
  if (!isResend) {
    return false;
  }
  const refusedByTheUseCase =
    useCaseRefusalStatuses.has(error.status) &&
    problem !== undefined &&
    problem.status === error.status &&
    refusals.has(problem.code);
  return !refusedByTheUseCase;
}
