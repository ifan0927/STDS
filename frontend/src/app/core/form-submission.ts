import {
  computed,
  DestroyRef,
  effect,
  inject,
  linkedSignal,
  Signal,
  untracked,
  WritableSignal,
} from '@angular/core';
import { FormGroup } from '@angular/forms';
import { Observable, Subscription } from 'rxjs';

import { IdempotentSubmission, outcomeUnknownReason } from './idempotency-key';
import { readProblem, showProblemOnForm } from './problem';

// Pages use it in applyEditable; they import it with FormSubmission.
export { setEditable } from './set-editable';

/** What FormSubmission uses of a form's IdempotentSubmission. */
export type Resendable<Result> = Pick<
  IdempotentSubmission<unknown, Result>,
  'outcomeUnknown' | 'resend' | 'forget'
>;

export interface FormSubmissionOptions<Resent> {
  /**
   * The record the form belongs to: its id, or undefined for a new record.
   * Compared with ===, so a primitive. When it changes (the router reuses
   * the page for /users/a/edit to /users/b/edit), the submission starts
   * afresh.
   */
  record: Signal<unknown>;
  /** The form that gets the backend's field errors. */
  form: FormGroup;
  /** Whether the backend allows saving; without it nothing is sent. */
  canSave: Signal<boolean>;
  /**
   * Locks or unlocks the page's fields. `editable` is false while a
   * request is in flight, while an outcome is unknown, and without
   * canSave; the page adds its own locks (e.g. an email that may no longer
   * change) and leaves the rest to setEditable. Called in an effect, so a
   * signal it reads runs it again, and also at the moments described in
   * FormSubmission.
   */
  applyEditable: (editable: boolean) => void;
  /**
   * The form's IdempotentSubmission, for a create (ADR 0010). The page
   * sends its first attempt with send(() => idempotent.submit(body), ...);
   * while the outcome is unknown, send() refuses and only resend() sends.
   * Moving to another record forgets an unknown outcome (forget()).
   */
  idempotent?: Resendable<Resent>;
}

/**
 * Sends a form's request and shows its answer: the rules every form page
 * follows, in one place. Create one per form in a field initializer (it
 * needs an injection context), after the fields its options read:
 *
 *   import { savedMessage } from '../../../core/saved-message';
 *
 *   export class ThingFormPage {
 *     protected readonly submission = new FormSubmission({
 *       record: this.id, form: this.form, canSave: this.canSave,
 *       applyEditable: (editable) => setEditable(this.form, editable),
 *     });
 *     protected save(): void {
 *       const body = this.form.getRawValue();
 *       this.submission.send(() => this.api.update(this.id(), body), () => {
 *         this.message.success(savedMessage);
 *         void this.router.navigate(['/things']);
 *       });
 *     }
 *   }
 *
 * The template shows `submission.saving()` on the button (loading and
 * disabled) and `submission.formErrors()` above the form.
 *
 * The rules:
 *
 * - A request belongs to the record it was sent for. Moving to another
 *   record or leaving the page cancels it, and resets `saving` and
 *   `formErrors`; an answer that still arrives for another record is
 *   dropped. Otherwise a's errors would land on b's fields, or a's success
 *   would take the person away from b. (The backend may still carry out a
 *   cancelled request; only its answer is dropped.)
 * - send() and resend() check themselves that sending is allowed: canSave,
 *   nothing in flight, and the right side of an unknown outcome. Not only
 *   the button: a second click (or Enter) can arrive before the page
 *   renders the disabled button, and would send twice; for a create, with
 *   a second key.
 * - The fields lock the moment a request is sent, not at an effect's next
 *   run: until then the person could still type, and the form would show
 *   something other than what was sent (and what a resend sends).
 * - On failure the fields unlock first, then the backend's errors go on
 *   them (showProblemOnForm): enabling a field re-runs its validators,
 *   which would drop errors put on it before.
 * - When the outcome is unknown (IdempotentSubmission), the form stays
 *   locked and `formErrors` holds only the reason (outcomeUnknownReason),
 *   for the page's warning.
 * - An unknown outcome belongs to the record it was sent for too. Moving
 *   to another record forgets it, as leaving the page does: there the
 *   fields follow canSave, resend() sends nothing, and send() is a new
 *   submission with a new key. Otherwise b would stay locked, and a resend
 *   on b would send a's form with a's key. The person checks the list for
 *   a. An answer for a that arrives after the change is forgotten with it.
 * - On success the page's continuation runs: the short message and where
 *   to go are the page's (feedback.md), so they stay visible there. The
 *   form stays locked after a success: until the continuation has taken
 *   the person elsewhere, a second press would send again (for a create,
 *   a second record). No page stays on its form after saving yet.
 */
export class FormSubmission<Resent = unknown> {
  /** Whether this record's request is in flight (or has succeeded). */
  readonly saving: Signal<boolean>;
  /** The last failed send's messages: above the form, or the reason in the outcome-unknown warning. */
  readonly formErrors: Signal<string[]>;
  /** True while this record's last create may or may not have been saved; see IdempotentSubmission. */
  readonly outcomeUnknown: Signal<boolean>;

  private readonly savingState: WritableSignal<boolean>;
  private readonly errorsState: WritableSignal<string[]>;
  /** Whether a request has been sent for the record on screen: an unknown outcome is that record's. */
  private readonly sentForRecord: WritableSignal<boolean>;
  private readonly editable: Signal<boolean>;
  /** Whether a request may be sent now: the backend allows saving, and none is in flight. */
  private readonly canSend: Signal<boolean>;
  /** The request in flight and the record it was sent for, so it can be cancelled. */
  private inFlight: { record: unknown; subscription: Subscription } | undefined;
  /** Set by abandon(): nothing is sent any more. */
  private abandoned = false;

  constructor(private readonly options: FormSubmissionOptions<Resent>) {
    const { record, canSave, idempotent } = options;
    // Both belong to one record: another record starts them afresh.
    this.savingState = linkedSignal({ source: record, computation: () => false });
    this.errorsState = linkedSignal<unknown, string[]>({ source: record, computation: () => [] });
    this.saving = this.savingState.asReadonly();
    this.formErrors = this.errorsState.asReadonly();
    // Another record has no unknown outcome from the moment it is shown,
    // before the effect below forgets the last record's.
    this.sentForRecord = linkedSignal({ source: record, computation: () => false });
    this.outcomeUnknown = computed(
      () => this.sentForRecord() && (idempotent?.outcomeUnknown() ?? false),
    );
    this.editable = computed(() => canSave() && !this.saving() && !this.outcomeUnknown());
    this.canSend = computed(() => canSave() && !this.saving());

    // Lock and unlock the fields whenever anything applyEditable reads changes.
    effect(() => this.applyEditable());
    // Cancel a request sent for another record, and forget its unknown
    // outcome (see the class), including one its answer set after the
    // record changed. Only for another one: this effect's first run must
    // not cancel a request sent before it.
    effect(() => {
      const shown = record();
      untracked(() => {
        if (this.inFlight && this.inFlight.record !== shown) {
          this.cancel();
          idempotent?.forget();
        }
      });
    });
    inject(DestroyRef).onDestroy(() => this.cancel());
  }

  /**
   * Sends `request()` for the record on screen, if it may be sent now; see
   * the class. `request` is called only then: e.g. an IdempotentSubmission
   * makes its key in submit(). `saved` gets the answer.
   */
  send<Result>(request: () => Observable<Result>, saved: (result: Result) => void): void {
    // While the last create's outcome is unknown only resend() may send.
    if (this.abandoned || !this.canSend() || this.outcomeUnknown()) {
      return;
    }
    if (!this.sentForRecord()) {
      // Another record's unknown outcome the effect has not forgotten yet.
      this.options.idempotent?.forget();
    }
    this.run(request(), saved);
  }

  /** Sends the create whose outcome is unknown again, unchanged (IdempotentSubmission.resend). */
  resend(saved: (result: Resent) => void): void {
    const { idempotent } = this.options;
    if (this.abandoned || !idempotent || !this.canSend() || !this.outcomeUnknown()) {
      return;
    }
    this.run(idempotent.resend(), saved);
  }

  /**
   * Stops for good: cancels the request in flight, dropping its answer (success or refusal),
   * and sends nothing more. Nothing on screen changes: no error, the fields stay as they are.
   * For a form going away but not destroyed yet: DialogForm calls it as its dialog starts to close.
   */
  abandon(): void {
    this.abandoned = true;
    this.cancel();
  }

  private run<Result>(request: Observable<Result>, saved: (result: Result) => void): void {
    // A request for another record the effect has not cancelled yet: one in flight at a time.
    this.cancel();
    this.savingState.set(true);
    this.sentForRecord.set(true);
    // Lock now, not at the effect's next run (see the class).
    this.applyEditable();
    this.errorsState.set([]);
    // The effect cancels only when it next runs; an answer that arrives
    // after the record changed but before that is dropped here.
    const sentFor = this.options.record();
    const isForThisRecord = () => this.options.record() === sentFor;
    const subscription = request.subscribe({
      next: (result) => {
        if (isForThisRecord()) {
          saved(result);
        }
      },
      error: (error: unknown) => {
        if (!isForThisRecord()) {
          return;
        }
        this.savingState.set(false);
        // Unlocks only after a definite answer: nothing was saved, so the
        // person may correct the form. Now, before the errors go on the
        // fields: enabling a field drops its errors.
        this.applyEditable();
        if (this.outcomeUnknown()) {
          // It may have been saved: the form keeps what was sent, locked.
          this.errorsState.set([outcomeUnknownReason(error)]);
          return;
        }
        this.errorsState.set(showProblemOnForm(this.options.form, readProblem(error)));
      },
    });
    this.inFlight = { record: sentFor, subscription };
  }

  private applyEditable(): void {
    this.options.applyEditable(this.editable());
  }

  private cancel(): void {
    this.inFlight?.subscription.unsubscribe();
    this.inFlight = undefined;
  }
}
