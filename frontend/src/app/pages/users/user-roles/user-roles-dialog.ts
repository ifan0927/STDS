import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzCheckboxModule, NzCheckboxOption } from 'ng-zorro-antd/checkbox';
import { NzFormModule } from 'ng-zorro-antd/form';

import { PlatformService } from '../../../api/generated/client';
import type { Role, User } from '../../../api/generated/client/model';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { serverErrors } from '../../../core/problem';
import { viewStateFor } from '../../../core/view-state';
import { DialogFormContent } from '../../../templates/dialog-form/dialog-form';
import { DialogFormFrame } from '../../../templates/dialog-form/dialog-form-frame';

/**
 * 指派角色, in a dialog opened from the people list's row (DialogForm):
 * replaces the person's roles with the boxes checked, and closes with the
 * person as the backend returns them. The backend enforces the role rules
 * (e.g. you cannot remove your own admin role) and explains a refusal.
 *
 * The person is the list row as it was when the dialog opened; the title
 * names them, so the body shows only the roles.
 */
@Component({
  selector: 'app-user-roles-dialog',
  imports: [ReactiveFormsModule, NzCheckboxModule, NzFormModule, DialogFormFrame],
  templateUrl: './user-roles-dialog.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserRolesDialog extends DialogFormContent<User, User> {
  private readonly api = inject(PlatformService);

  private readonly roles = rxResource({ stream: () => this.api.listRoles() });
  /** 載入中 or the failure in place of the boxes, until the role list has loaded. */
  protected readonly state = computed(() => viewStateFor({ resources: [this.roles] }));
  /** One checkbox per role GET /roles lists, labelled with its name. */
  protected readonly roleOptions = computed<NzCheckboxOption[]>(() =>
    this.roles.hasValue()
      ? this.roles.value().items.map(({ code, name }) => ({ label: name, value: code }))
      : [],
  );

  /** Whether the backend allows assigning roles to this person; without it the dialog only shows. */
  protected readonly canSave = this.data.allowedActions.includes('platform.user.assign_roles');
  // Checked with the person's current roles; the row does not change while the dialog is open.
  protected readonly form = new FormGroup({
    roles: new FormControl<Role[]>([...this.data.roles], { nonNullable: true }),
  });
  protected readonly serverErrors = serverErrors;
  /** Sends the boxes for this person (core/form-submission.ts has the rules). */
  protected readonly submission = new FormSubmission({
    record: signal(this.data.id),
    form: this.form,
    canSave: signal(this.canSave),
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  protected save(): void {
    // The full set of checked roles: the contract replaces, it does not add.
    const roles = this.form.getRawValue();
    this.submission.send(
      () => this.api.assignUserRoles(this.data.id, roles),
      (person) => this.closeAfterSave(person),
    );
  }
}
