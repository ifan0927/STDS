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

import { PlatformService } from '../../../api/generated/client';
import type { Role } from '../../../api/generated/client/model';
import { GetUserParams } from '../../../api/generated/zod/platform/platform.zod';
import { checkedPathParam } from '../../../core/path-param';
import { readProblem, serverErrors, showProblemOnForm } from '../../../core/problem';
import { viewStateFor } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';

// An address whose id the contract does not accept: never sent (core/path-param.ts).
const personNotFound = { title: '找不到此人員', description: '網址中的人員識別碼不正確。' };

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
    PageBody,
    PageFrame,
    Panel,
  ],
  templateUrl: './user-roles-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserRolesPage {
  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);

  /**
   * The `:id` path parameter, checked against the contract: it goes into
   * GET /users/{id}, which declares it a UUID. This page's route always
   * has one; invalid when the address holds anything else, which is never
   * sent (core/path-param.ts says why).
   */
  private readonly idParam = checkedPathParam('id', GetUserParams.shape.id);
  /** The person's id; undefined when the address's id is invalid. */
  private readonly id = computed(() => {
    const param = this.idParam();
    return param.status === 'valid' ? param.value : undefined;
  });
  /** An address whose id the contract does not accept: shown as not found. */
  private readonly invalidId = computed(() => this.idParam().status === 'invalid');

  // Both stay idle (nothing to load) for an invalid id: the page sends no
  // request at all, and without a loaded person 儲存 never shows.
  protected readonly person = rxResource({
    params: () => this.id(),
    stream: ({ params: id }) => this.api.getUser(id),
  });
  private readonly roles = rxResource({
    params: () => (this.invalidId() ? undefined : true),
    stream: () => this.api.listRoles(),
  });

  /** What the frame shows instead of the person and the form, until both have loaded. */
  protected readonly state = computed(() =>
    viewStateFor({
      invalidAddress: this.invalidId() ? personNotFound : undefined,
      loading: this.person.isLoading() || this.roles.isLoading(),
      error: this.person.error() ?? this.roles.error(),
    }),
  );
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
