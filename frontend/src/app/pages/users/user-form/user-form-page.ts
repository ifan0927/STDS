import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzSpinModule } from 'ng-zorro-antd/spin';
import { Observable } from 'rxjs';

import { PlatformService } from '../../../api/generated/client';
import type { UserDetails } from '../../../api/generated/client/model';
import {
  userDetailsDisplayNameMax,
  userDetailsEmailMax,
} from '../../../api/generated/zod/stdsApi.schemas.zod';
import { CurrentUser } from '../../../core/current-user';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pathParam } from '../../../core/path-param';
import { readProblem, serverErrors, showProblemOnForm } from '../../../core/problem';
import { LoadError } from '../../../layout/load-error/load-error';

// A 403 to 重新送出 refuses the resend, not the first attempt: the
// backend checks permission before it looks up the key (ADR 0010), so
// nothing tells whether the person was created.
const cannotCheckMessage = '目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。';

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
    NzSpinModule,
    LoadError,
  ],
  templateUrl: './user-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserFormPage {
  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly currentUser = inject(CurrentUser);

  /** The `:id` path parameter; undefined on /users/new. */
  private readonly id = pathParam('id');
  protected readonly isNew = computed(() => this.id() === undefined);

  // Stays idle (nothing to load) on /users/new.
  protected readonly person = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getUser(id),
  });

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
  /** Messages for the top of the form, from the last failed save. */
  protected readonly formErrors = signal<string[]>([]);
  protected readonly saving = signal(false);
  protected readonly serverErrors = serverErrors;
  // maxlength comes from the contract; the backend still checks the length.
  protected readonly emailMax = userDetailsEmailMax;
  protected readonly displayNameMax = userDetailsDisplayNameMax;

  // Creating sends an Idempotency-Key; while the outcome of an attempt is
  // unknown, the form stays read-only and only 重新送出 sends (ADR 0010).
  protected readonly creation = new IdempotentSubmission((details: UserDetails, key: string) =>
    this.api.createUser(details, { 'Idempotency-Key': key }),
  );

  constructor() {
    // Fill the form once the person has loaded, then lock what may not change.
    effect(() => {
      if (this.person.hasValue()) {
        const { email, displayName } = this.person.value();
        this.form.setValue({ email, displayName });
      }
      if (this.canSave()) {
        this.form.enable();
      } else {
        this.form.disable();
      }
      if (this.emailLocked()) {
        this.form.controls.email.disable();
      }
    });
  }

  protected save(): void {
    // getRawValue includes a locked email: the contract wants both fields.
    const details = this.form.getRawValue();
    const id = this.id();
    this.send(id === undefined ? this.creation.submit(details) : this.api.updateUser(id, details));
  }

  /** 重新送出: the create whose outcome is unknown, unchanged. */
  protected resend(): void {
    this.send(this.creation.resend());
  }

  private send(request: Observable<unknown>): void {
    this.saving.set(true);
    this.formErrors.set([]);
    request.subscribe({
      next: () => {
        this.message.success('已儲存');
        // Back to the list as it was: the list passed its query parameters along.
        void this.router.navigate(['/users'], { queryParamsHandling: 'preserve' });
      },
      error: (error: unknown) => {
        this.saving.set(false);
        const problem = readProblem(error);
        if (this.creation.outcomeUnknown()) {
          // The person may already exist: lock what was sent until it is resolved.
          this.form.disable();
          this.formErrors.set([isForbidden(error) ? cannotCheckMessage : problem.message]);
          return;
        }
        // A definite answer: nothing was saved, so the person may correct the
        // form. Only an unknown outcome locks a form that can save; unlock it
        // before showing the messages, as enable() clears the fields' errors.
        if (this.form.disabled) {
          this.form.enable();
        }
        this.formErrors.set(showProblemOnForm(this.form, problem));
      },
    });
  }
}
