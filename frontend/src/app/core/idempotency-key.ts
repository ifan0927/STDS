import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import { computed, signal } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { Problem } from '../api/generated/zod/stdsApi.schemas.zod';

/** One attempt: exactly what was sent, and its Idempotency-Key. */
interface Attempt<Body> {
  body: Body;
  key: string;
}

/**
 * Sends a create form's submissions with an Idempotency-Key (ADR 0010).
 * Create one per form, with the request that takes the key:
 *
 *   private readonly creation = new IdempotentSubmission((body: UserDetails, key: string) =>
 *     this.api.createUser(body, { 'Idempotency-Key': key }),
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
 * A definite answer ends that (see outcomeIsUnknown): on success the
 * record exists; on a refusal nothing was saved (the backend keeps only
 * successes), so the person may correct the form and the next submit()
 * uses a new key.
 */
export class IdempotentSubmission<Body, Result> {
  private readonly unresolved = signal<Attempt<Body> | null>(null);

  /** True while the last attempt may or may not have been saved. */
  readonly outcomeUnknown = computed(() => this.unresolved() !== null);

  constructor(private readonly send: (body: Body, key: string) => Observable<Result>) {}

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

  private attempt(attempt: Attempt<Body>, isResend: boolean): Observable<Result> {
    return this.send(attempt.body, attempt.key).pipe(
      tap({
        next: () => this.unresolved.set(null),
        error: (error: unknown) =>
          this.unresolved.set(outcomeIsUnknown(error, isResend) ? attempt : null),
      }),
    );
  }
}

/**
 * Whether a failed request leaves it unknown if the backend saved it.
 *
 * Unknown after any attempt: status 0 (no response at all: the network
 * dropped, or the request was cut off), any 5xx (a proxy or gateway may
 * give up with 502/503/504 while the backend goes on and saves; a 500 says
 * something failed, not that nothing was saved), errors that are not HTTP
 * responses (e.g. an answer that could not be read), and 409
 * `platform.idempotency_in_progress` (an attempt with this key is still
 * running and may yet be saved).
 *
 * Any other 4xx answers a first attempt definitely: its key is new, so
 * there is no earlier attempt, and the refusal means nothing was saved.
 *
 * A resend asks about the earlier attempt, and a 4xx answers that only if
 * the backend gave it after looking up the key. ADR 0010 fixes the order:
 * login check, permission check, then, in one transaction, lock the key,
 * look up a saved result, run the use case. A 401 (the session ended) or a
 * 403 (the permission was removed since) comes before the lookup and says
 * nothing about the earlier attempt, so the outcome stays unknown. (After
 * a 401 the interceptor loads /login, which drops this state: the person
 * has to check the list.) Every other 4xx resolves it as not saved: the
 * use case refused after the lookup found no saved result (422 field
 * errors, 409 `platform.user_email_taken`, 404), or the refusal depends
 * only on the request (contract checks), which is the same request as the
 * earlier attempt, so that was refused too.
 */
function outcomeIsUnknown(error: unknown, isResend: boolean): boolean {
  if (!(error instanceof HttpErrorResponse) || error.status < 400 || error.status >= 500) {
    return true;
  }
  if (Problem.safeParse(error.error).data?.code === 'platform.idempotency_in_progress') {
    return true;
  }
  const beforeKeyLookup =
    error.status === HttpStatusCode.Unauthorized || error.status === HttpStatusCode.Forbidden;
  return isResend && beforeKeyLookup;
}
