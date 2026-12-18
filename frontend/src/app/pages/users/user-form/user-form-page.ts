import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  linkedSignal,
  untracked,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { Observable, Subscription } from 'rxjs';

import { PlatformService } from '../../../api/generated/client';
import type { UserDetails } from '../../../api/generated/client/model';
import { GetUserParams } from '../../../api/generated/zod/platform/platform.zod';
import {
  userDetailsDisplayNameMax,
  userDetailsEmailMax,
} from '../../../api/generated/zod/stdsApi.schemas.zod';
import { CurrentUser } from '../../../core/current-user';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { checkedPathParam } from '../../../core/path-param';
import { readProblem, serverErrors, showProblemOnForm } from '../../../core/problem';
import { viewStateFor } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';

// A 403 to 重新送出 refuses the resend, not the first attempt: the
// backend checks permission before it looks up the key (ADR 0010), so
// nothing tells whether the person was created.
const cannotCheckMessage = '目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。';

/**
 * The codes createUser refuses with: its validation (domain.ValidateNewUser
 * in backend/internal/platform/domain/user.go) and the store's taken email
 * (userWriteError in backend/internal/platform/infrastructure/postgres/
 * user_store.go). Only these, on a resend, prove the person was not
 * created (IdempotentSubmission). A code the use case starts to return
 * must be added here; until then such a refusal keeps the form read-only.
 */
const createUserRefusals = [
  'platform.user_email_required',
  'platform.user_email_invalid',
  'platform.user_email_domain_not_allowed',
  'platform.user_email_taken',
  'platform.user_name_required',
  'platform.user_name_too_long',
  'platform.user_name_invalid',
] as const;

// An address whose id the contract does not accept: never sent (core/path-param.ts).
const personNotFound = { title: '找不到此人員', description: '網址中的人員識別碼不正確。' };

function isForbidden(error: unknown): boolean {
  return error instanceof HttpErrorResponse && error.status === HttpStatusCode.Forbidden;
}

/**
 * 新增人員 (/users/new) and 編輯人員 (/users/:id/edit). The backend checks
 * every value; this page only sends them and shows the backend's messages.
 */
@Component({
  selector: 'app-user-form-page',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzAlertModule,
    NzButtonModule,
    NzFlexModule,
    NzFormModule,
    NzInputModule,
    PageBody,
    PageFrame,
    Panel,
  ],
  templateUrl: './user-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserFormPage {
  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly currentUser = inject(CurrentUser);

  /**
   * The `:id` path parameter, checked against the contract: it goes into
   * GET and PUT /users/{id}, which both declare it a UUID. Absent on
   * /users/new; invalid when the address holds anything else, which is
   * never sent (core/path-param.ts says why).
   */
  private readonly idParam = checkedPathParam('id', GetUserParams.shape.id);
  /** The person's id; undefined on /users/new and when the address's id is invalid. */
  private readonly id = computed(() => {
    const param = this.idParam();
    return param.status === 'valid' ? param.value : undefined;
  });
  protected readonly isNew = computed(() => this.idParam().status === 'absent');
  /** An edit address whose id the contract does not accept: shown as not found. */
  private readonly invalidId = computed(() => this.idParam().status === 'invalid');

  // Stays idle (nothing to load) on /users/new and for an invalid id.
  protected readonly person = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getUser(id),
  });
  /** What the frame shows instead of the form, until the person has loaded. */
  protected readonly state = computed(() =>
    viewStateFor({
      invalidAddress: this.invalidId() ? personNotFound : undefined,
      loading: this.person.isLoading(),
      error: this.person.error(),
    }),
  );

  /** Whether the backend allows saving; without it the form is read-only. */
  protected readonly canSave = computed(() =>
    this.isNew()
      ? this.currentUser.can('platform.user.create')
      : this.person.hasValue() &&
        this.person.value().allowedActions.includes('platform.user.update'),
  );
  protected readonly emailLocked = computed(
    () => this.person.hasValue() && !this.person.value().emailEditable,
  );

  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true }),
    displayName: new FormControl('', { nonNullable: true }),
  });
  // Both belong to the form of one id: moving to another person (the
  // router reuses this page) starts them afresh.
  /** Messages for the top of the form, from the last failed save. */
  protected readonly formErrors = linkedSignal<string | undefined, string[]>({
    source: this.id,
    computation: () => [],
  });
  /** Whether this form's request is in flight. */
  protected readonly saving = linkedSignal({ source: this.id, computation: () => false });
  /** The request in flight, so it can be cancelled; see constructor. */
  private inFlight: Subscription | undefined;
  protected readonly serverErrors = serverErrors;
  // maxlength comes from the contract; the backend still checks the length.
  protected readonly emailMax = userDetailsEmailMax;
  protected readonly displayNameMax = userDetailsDisplayNameMax;

  // Creating sends an Idempotency-Key; while the outcome of an attempt is
  // unknown, the form stays read-only and only 重新送出 sends (ADR 0010).
  protected readonly creation = new IdempotentSubmission(
    (details: UserDetails, key: string) => this.api.createUser(details, { 'Idempotency-Key': key }),
    { refusals: createUserRefusals },
  );

  constructor() {
    // Fill the form once the person has loaded.
    effect(() => {
      if (this.person.hasValue()) {
        const { email, displayName } = this.person.value();
        this.form.setValue({ email, displayName });
      }
    });
    // Lock and unlock the fields whenever anything applyLocks reads changes.
    effect(() => this.applyLocks());
    // A response is handled only by the form that sent it. Moving to
    // another person (/users/a/edit to /users/b/edit reuses this page) or
    // leaving the page cancels the request in flight; otherwise its answer
    // would show a's errors on b's fields, or a create's success would
    // navigate away from the form the person has moved on to. (The backend
    // may still carry out a cancelled request; only its answer is dropped.)
    effect(() => {
      this.id();
      untracked(() => this.inFlight?.unsubscribe());
    });
    inject(DestroyRef).onDestroy(() => this.inFlight?.unsubscribe());
  }

  /**
   * Whether a request may be sent now: the backend allows saving, and no
   * request is in flight. Checked by save() and resend() themselves, not
   * only by the buttons: a second click (or Enter) can arrive before the
   * page renders the disabled button, and would send a second request,
   * for a create with a second key.
   */
  private readonly canSend = computed(() => this.canSave() && !this.saving());

  protected save(): void {
    // While the last create's outcome is unknown only 重新送出 may send.
    if (!this.canSend() || this.creation.outcomeUnknown()) {
      return;
    }
    // getRawValue includes a locked email: the contract wants both fields.
    const details = this.form.getRawValue();
    if (this.isNew()) {
      this.send(this.creation.submit(details));
      return;
    }
    // Only a valid id reaches the API; canSave is false without one anyway.
    const id = this.id();
    if (id !== undefined) {
      this.send(this.api.updateUser(id, details));
    }
  }

  /** 重新送出: the create whose outcome is unknown, unchanged. */
  protected resend(): void {
    if (!this.canSend() || !this.creation.outcomeUnknown()) {
      return;
    }
    this.send(this.creation.resend());
  }

  /**
   * Which fields may change. None while a request is in flight (the form
   * must show what is being sent: a resend sends exactly that), none while
   * its outcome is unknown, none when the backend does not allow saving;
   * and not a locked email.
   */
  private applyLocks(): void {
    const editable = this.canSave() && !this.saving() && !this.creation.outcomeUnknown();
    setEditable(this.form.controls.displayName, editable);
    setEditable(this.form.controls.email, editable && !this.emailLocked());
  }

  private send(request: Observable<unknown>): void {
    this.saving.set(true);
    // Lock now, not at the effect's next run: until then the person could
    // still type, and the form would show something other than what was
    // sent (and what a resend sends).
    this.applyLocks();
    this.formErrors.set([]);
    // The effect above cancels only when it next runs; an answer that
    // arrives after the address moved but before that is dropped here.
    const sentFor = this.id();
    const isThisForm = () => this.id() === sentFor;
    this.inFlight = request.subscribe({
      next: () => {
        if (!isThisForm()) {
          return;
        }
        this.message.success('已儲存');
        // Back to the list as it was: the list passed its query parameters along.
        void this.router.navigate(['/users'], { queryParamsHandling: 'preserve' });
      },
      error: (error: unknown) => {
        if (!isThisForm()) {
          return;
        }
        this.saving.set(false);
        // Unlocks the form only after a definite answer: nothing was saved,
        // so the person may correct it. Now, not at the effect's next run:
        // enabling a field drops its errors, so it must come before
        // showProblemOnForm puts the backend's errors on the fields.
        this.applyLocks();
        const problem = readProblem(error);
        if (this.creation.outcomeUnknown()) {
          // The person may already exist: the form keeps what was sent, locked.
          this.formErrors.set([isForbidden(error) ? cannotCheckMessage : problem.message]);
          return;
        }
        this.formErrors.set(showProblemOnForm(this.form, problem));
      },
    });
  }
}

// enable() and disable() re-run the control's validators, which drops the
// backend's errors on it. So a control changes only when its state differs,
// and the effect running applyLocks again leaves those errors in place.
function setEditable(control: AbstractControl, editable: boolean): void {
  if (editable && control.disabled) {
    control.enable();
  } else if (!editable && control.enabled) {
    control.disable();
  }
}
