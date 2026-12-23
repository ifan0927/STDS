import { ChangeDetectionStrategy, Component, computed, ElementRef, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';

import { pageNames } from '../../../core/shared-text';
import { PlatformService } from '../../../api/generated/client';
import type { UserDetails } from '../../../api/generated/client/model';
import { GetUserParams } from '../../../api/generated/zod/platform/platform.zod';
import {
  UserDetails as userDetailsSchema,
  userDetailsDisplayNameMax,
  userDetailsEmailMax,
} from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { CurrentUser } from '../../../core/current-user';
import { fillOncePerRecord } from '../../../core/fill-once-per-record';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { checkedPathParam } from '../../../core/path-param';
import { serverErrors } from '../../../core/problem';
import { savedMessage } from '../../../core/saved-message';
import { viewStateFor } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { FormFields, FormPage } from '../../../templates/form-page/form-page-frame';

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

const creationRecoveryDescription =
  '伺服器沒有明確回覆，這位人員可能已經新增。確認之前無法修改內容：請按「重新送出」以相同內容再送一次（已新增的不會重複新增），或回到清單確認。';

const fieldLabels = { email: 'Email', displayName: '顯示名稱' };

/**
 * 新增人員 (/users/new) and 編輯人員 (/users/:id/edit). The backend checks
 * every value; contract hints can prevent an invalid submission.
 */
@Component({
  selector: 'app-user-form-page',
  imports: [
    ReactiveFormsModule,
    NzFormModule,
    NzInputModule,
    PageBody,
    PageFrame,
    FormFields,
    FormPage,
  ],
  templateUrl: './user-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserFormPage {
  protected readonly pageNames = pageNames;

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
      resources: [this.person],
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
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly checks = contractChecks(
    userDetailsSchema,
    this.form.controls,
    fieldLabels,
    (name) => this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus(),
  );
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

  /**
   * Sends the form for the person on screen, and shows the answer: its
   * `saving` and `formErrors` belong to that person, and moving to another
   * one (the router reuses this page) or leaving cancels the request in
   * flight (core/form-submission.ts has the rules).
   */
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: this.canSave,
    idempotent: this.creation,
    // Nothing may change while the submission says so; the email also not
    // once the backend has locked it.
    applyEditable: (editable) => {
      setEditable(this.form.controls.displayName, editable);
      setEditable(this.form.controls.email, editable && !this.emailLocked());
    },
  });

  constructor() {
    // Fill the form once the person has loaded; not again when they reload,
    // which would overwrite what the person typed and the backend's errors.
    fillOncePerRecord(this.id, this.person, ({ email, displayName }) => {
      this.checks.reset();
      this.form.reset({ email, displayName });
    });
  }

  protected save(): void {
    this.checks.save(() => this.send());
  }

  private send(): void {
    // getRawValue includes a locked email: the contract wants both fields.
    const details = this.form.getRawValue();
    if (this.isNew()) {
      // Refused while the last create's outcome is unknown: only 重新送出 may send.
      this.submission.send(
        () => this.creation.submit(details),
        () => this.saved(),
      );
      return;
    }
    // Only a valid id reaches the API; canSave is false without one anyway.
    const id = this.id();
    if (id !== undefined) {
      this.submission.send(
        () => this.api.updateUser(id, details),
        () => this.saved(),
      );
    }
  }

  protected readonly creationRecovery = {
    description: creationRecoveryDescription,
    saved: () => this.saved(),
  };

  /** After a save: a short message, and back to the list as it was. */
  private saved(): void {
    this.message.success(savedMessage);
    // The list passed its query parameters along.
    void this.router.navigate(['/users'], { queryParamsHandling: 'preserve' });
  }
}
