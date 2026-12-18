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
import { NzCheckboxModule, NzCheckboxOption } from 'ng-zorro-antd/checkbox';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzSpinModule } from 'ng-zorro-antd/spin';

import { PlatformService } from '../../../api/generated/client';
import type { Role } from '../../../api/generated/client/model';
import { pathParam } from '../../../core/path-param';
import { readProblem, serverErrors, showProblemOnForm } from '../../../core/problem';
import { LoadError } from '../../../layout/load-error/load-error';

/**
 * 指派角色 (/users/:id/roles): replaces the person's roles with the boxes
 * checked. The backend enforces the role rules (e.g. you cannot remove
 * your own admin role) and explains a refusal.
 */
@Component({
  selector: 'app-user-roles-page',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzAlertModule,
    NzButtonModule,
    NzCheckboxModule,
    NzDescriptionsModule,
    NzFlexModule,
    NzFormModule,
    NzSpinModule,
    LoadError,
  ],
  templateUrl: './user-roles-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserRolesPage {
  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);

  /** The `:id` path parameter; this page's route always has one. */
  private readonly id = pathParam('id');

  protected readonly person = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getUser(id),
  });
  private readonly roles = rxResource({ stream: () => this.api.listRoles() });

  protected readonly loading = computed(() => this.person.isLoading() || this.roles.isLoading());
  protected readonly loadError = computed(() => this.person.error() ?? this.roles.error());
  /** One checkbox per role GET /roles lists, labelled with its name. */
  protected readonly roleOptions = computed<NzCheckboxOption[]>(() =>
    this.roles.hasValue()
      ? this.roles.value().items.map(({ code, name }) => ({ label: name, value: code }))
      : [],
  );
  /** Whether the backend allows assigning roles; without it the page is read-only. */
  protected readonly canSave = computed(
    () =>
      this.person.hasValue() &&
      this.person.value().allowedActions.includes('platform.user.assign_roles'),
  );

  protected readonly form = new FormGroup({
    roles: new FormControl<Role[]>([], { nonNullable: true }),
  });
  /** Messages for the top of the form, from the last failed save. */
  protected readonly formErrors = signal<string[]>([]);
  protected readonly saving = signal(false);
  protected readonly serverErrors = serverErrors;

  constructor() {
    // Check the person's current roles once loaded; lock the boxes if read-only.
    effect(() => {
      if (this.person.hasValue()) {
        this.form.setValue({ roles: this.person.value().roles });
      }
      if (this.canSave()) {
        this.form.enable();
      } else {
        this.form.disable();
      }
    });
  }

  protected save(): void {
    // The person on screen; 儲存 shows only once they have loaded.
    if (!this.person.hasValue()) {
      return;
    }
    const { id } = this.person.value();
    this.saving.set(true);
    this.formErrors.set([]);
    // The full set of checked roles: the contract replaces, it does not add.
    this.api.assignUserRoles(id, this.form.getRawValue()).subscribe({
      next: () => {
        this.message.success('已儲存');
        void this.router.navigate(['/users'], { queryParamsHandling: 'preserve' });
      },
      error: (error: unknown) => {
        this.saving.set(false);
        this.formErrors.set(showProblemOnForm(this.form, readProblem(error)));
      },
    });
  }
}
