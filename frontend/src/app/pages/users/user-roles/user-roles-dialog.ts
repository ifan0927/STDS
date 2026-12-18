import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzCheckboxModule, NzCheckboxOption } from 'ng-zorro-antd/checkbox';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFormModule } from 'ng-zorro-antd/form';

import { PlatformService } from '../../../api/generated/client';
import type { Role, User } from '../../../api/generated/client/model';
import { fillOncePerRecord } from '../../../core/fill-once-per-record';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { serverErrors } from '../../../core/problem';
import { viewStateFor } from '../../../core/view-state';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';

/** What the people list opens the dialog with: only which person. */
export type UserRolesDialogData = Pick<User, 'id'>;

/**
 * 指派角色, in a dialog opened from the people list's row (DialogForm):
 * replaces the person's roles with the boxes checked, and closes with the
 * person as the backend returns them. The backend enforces the role rules
 * (e.g. you cannot remove your own admin role) and explains a refusal.
 *
 * The person is loaded afresh when the dialog opens, not taken from the
 * list row: the save replaces every role, so boxes checked from a row
 * that is out of date would silently undo another administrator's change
 * made since the list loaded. The title names the person; the body shows
 * their Email too, so two people with the same name can be told apart.
 */
@Component({
  selector: 'app-user-roles-dialog',
  imports: [
    ReactiveFormsModule,
    NzCheckboxModule,
    NzDescriptionsModule,
    NzFormModule,
    DialogFormFrame,
  ],
  templateUrl: './user-roles-dialog.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserRolesDialog extends DialogFormContent<UserRolesDialogData, User> {
  private readonly api = inject(PlatformService);

  /** The dialog's one record, for the whole life of the dialog. */
  private readonly id = signal(this.data.id).asReadonly();
  protected readonly person = rxResource({ stream: () => this.api.getUser(this.data.id) });
  private readonly roles = rxResource({ stream: () => this.api.listRoles() });
  /**
   * 載入中, not found (the person is gone) or the failure in place of the
   * boxes, until both the person and the role list have loaded.
   */
  protected readonly state = computed(() => viewStateFor({ resources: [this.person, this.roles] }));
  /** One checkbox per role GET /roles lists, labelled with its name. */
  protected readonly roleOptions = computed<NzCheckboxOption[]>(() =>
    this.roles.hasValue()
      ? this.roles.value().items.map(({ code, name }) => ({ label: name, value: code }))
      : [],
  );

  /**
   * Whether the backend allows assigning roles to this person, as loaded
   * now; without it the dialog only shows.
   */
  protected readonly canSave = computed(
    () =>
      this.person.hasValue() &&
      this.person.value().allowedActions.includes('platform.user.assign_roles'),
  );
  protected readonly form = new FormGroup({
    roles: new FormControl<Role[]>([], { nonNullable: true }),
  });
  protected readonly serverErrors = serverErrors;
  /** Sends the boxes for this person (core/form-submission.ts has the rules). */
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: this.canSave,
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  constructor() {
    super();
    // Checked with the person's roles as loaded; once, so a reload would
    // not overwrite what the person checked since.
    fillOncePerRecord(this.id, this.person, ({ roles }) =>
      this.form.setValue({ roles: [...roles] }),
    );
  }

  protected save(): void {
    // The full set of checked roles: the contract replaces, it does not add.
    const roles = this.form.getRawValue();
    this.submission.send(
      () => this.api.assignUserRoles(this.data.id, roles),
      (person) => this.closeAfterSave(person),
    );
  }
}
