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

import { PlatformService } from '../../../api/generated/client';
import {
  userDetailsDisplayNameMax,
  userDetailsEmailMax,
} from '../../../api/generated/zod/stdsApi.schemas.zod';
import { CurrentUser } from '../../../core/current-user';
import { IdempotencyKey } from '../../../core/idempotency-key';
import { pathParam } from '../../../core/path-param';
import { readProblem, serverErrors, showProblemOnForm } from '../../../core/problem';
import { LoadError } from '../../../layout/load-error/load-error';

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

  // Sent with every attempt to create this person until one succeeds.
  private readonly idempotencyKey = new IdempotencyKey();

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
    const request =
      id === undefined
        ? this.api.createUser(details, { 'Idempotency-Key': this.idempotencyKey.current() })
        : this.api.updateUser(id, details);
    this.saving.set(true);
    this.formErrors.set([]);
    request.subscribe({
      next: () => {
        this.idempotencyKey.succeeded();
        this.message.success('已儲存');
        // Back to the list as it was: the list passed its query parameters along.
        void this.router.navigate(['/users'], { queryParamsHandling: 'preserve' });
      },
      error: (error: unknown) => {
        this.saving.set(false);
        this.formErrors.set(showProblemOnForm(this.form, readProblem(error)));
      },
    });
  }
}
