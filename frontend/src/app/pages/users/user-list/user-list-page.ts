import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, NavigationExtras, Router, RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzSegmentedModule, NzSegmentedOption } from 'ng-zorro-antd/segmented';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { pageNames, common } from '../../../core/shared-text';
import { PlatformService } from '../../../api/generated/client';
import type { User, UserAction, UserStatus } from '../../../api/generated/client/model';
import { listUsersQueryQMax } from '../../../api/generated/zod/platform/platform.zod';
import { CurrentUser } from '../../../core/current-user';
import { formatDateTime } from '../../../core/format';
import { lastPageIfPastEnd, toUrlParams, UrlValue } from '../../../core/list-query';
import { savedMessage } from '../../../core/saved-message';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { FilterWidth } from '../../../templates/list/filter-width';
import { List } from '../../../templates/list/list';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { UserRolesDialog } from '../user-roles/user-roles-dialog';
import {
  readSort,
  readUserListQuery,
  toRequestParams,
  userListDefaults,
  UserListQuery,
} from './user-list-query';
import { userStatusColors, userStatusLabels } from './user-status-labels';

/** The columns the backend can sort by (the contract's `sort` values, without `-`). */
type SortColumn = 'displayName' | 'email' | 'createdAt';

const roleSeparator = '、';
const deactivateConsequence = '停用後此人會立即被登出。';

function deactivateQuestion(displayName: string) {
  return `確定要停用 ${displayName} 嗎？` as const;
}

function deactivateSuccess(displayName: string) {
  return `已停用 ${displayName}` as const;
}

function assignRolesTitle(displayName: string) {
  return `指派角色：${displayName}` as const;
}

/**
 * 人員管理: one page of people, with search, a status filter, sorting, and
 * the actions the backend allows on each person.
 */
@Component({
  selector: 'app-user-list-page',
  imports: [
    FormsModule,
    RouterLink,
    NzButtonModule,
    NzFlexModule,
    NzIconModule,
    NzInputModule,
    // Provides NzModalService to ConfirmDialog and DialogForm.
    NzModalModule,
    NzSegmentedModule,
    NzTableModule,
    NzTagModule,
    FilterWidth,
    List,
    ListColumn,
    ListColumns,
    ListTable,
    RowActions,
    PageBody,
    PageFrame,
  ],
  providers: [ConfirmDialog, DialogForm],
  templateUrl: './user-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserListPage {
  protected readonly pageNames = pageNames;
  protected readonly common = common;

  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly confirmDialog = inject(ConfirmDialog);
  private readonly dialogForm = inject(DialogForm);
  private readonly message = inject(NzMessageService);
  protected readonly currentUser = inject(CurrentUser);

  // The router binds each URL query parameter to the input of the same name;
  // readUserListQuery checks them.
  readonly page = input<UrlValue>();
  readonly pageSize = input<UrlValue>();
  readonly sort = input<UrlValue>();
  readonly q = input<UrlValue>();
  readonly status = input<UrlValue>();

  protected readonly query = computed(() =>
    readUserListQuery({
      page: this.page(),
      pageSize: this.pageSize(),
      sort: this.sort(),
      q: this.q(),
      status: this.status(),
    }),
  );

  // Loads again whenever the query (that is, the URL) changes.
  protected readonly users = rxResource({
    params: () => this.query(),
    stream: ({ params }) => this.api.listUsers(toRequestParams(params)),
  });
  private readonly roles = rxResource({ stream: () => this.api.listRoles() });

  protected readonly rows = computed(() => (this.users.hasValue() ? this.users.value().items : []));
  protected readonly total = computed(() => (this.users.hasValue() ? this.users.value().total : 0));
  private readonly roleNames = computed(() =>
    this.roles.hasValue() ? new Map(this.roles.value().items.map((r) => [r.code, r.name])) : null,
  );

  protected readonly statusLabels = userStatusLabels;
  protected readonly statusColors = userStatusColors;
  // The status filter: 全部 (no filter, '') and each status.
  protected readonly statusOptions: NzSegmentedOption[] = [
    { label: common.all, value: '' },
    ...Object.entries(userStatusLabels).map(([value, label]) => ({ label, value })),
  ];
  // Sortable headers switch between these two; see sortBy.
  protected readonly sortDirections: NzTableSortOrder[] = ['ascend', 'descend'];
  protected readonly formatDateTime = formatDateTime;
  /** The search box's maxlength, from the contract. */
  protected readonly searchMaxLength = listUsersQueryQMax;

  constructor() {
    // A page past the end shows the new last page; see lastPageIfPastEnd.
    effect(() => {
      const lastPage = this.users.hasValue()
        ? lastPageIfPastEnd(this.query(), this.users.value())
        : null;
      if (lastPage !== null) {
        this.show({ ...this.query(), page: lastPage }, { replaceUrl: true });
      }
    });
  }

  /** Whether the backend allows `action` on this person; the only source of row buttons. */
  protected allows(user: User, action: UserAction): boolean {
    return user.allowedActions.includes(action);
  }

  /** Role names from GET /roles; the codes until the names arrive. */
  protected rolesOf(user: User): string {
    return user.roles.map((code) => this.roleNames()?.get(code) ?? code).join(roleSeparator);
  }

  protected sortOrder(column: SortColumn): 'ascend' | 'descend' | null {
    const sort = this.query().sort;
    return sort === column ? 'ascend' : sort === `-${column}` ? 'descend' : null;
  }

  /**
   * A click on a sortable header. Headers only switch between ascending and
   * descending (there is always a sort: the contract's default is `email`).
   * The table also reports `null` for the header that lost the sort; the
   * clicked header's report is the one that counts.
   */
  protected sortBy(column: SortColumn, order: string | null): void {
    if (order === null) {
      return;
    }
    const sort = readSort(order === 'descend' ? `-${column}` : column);
    this.show({ ...this.query(), sort, page: 1 });
  }

  protected goToPage(page: number): void {
    this.show({ ...this.query(), page });
  }

  protected search(text: string): void {
    this.show({ ...this.query(), q: text.trim(), page: 1 });
  }

  protected filterByStatus(status: UserStatus | ''): void {
    this.show({ ...this.query(), status: status || null, page: 1 });
  }

  protected confirmDeactivate(user: User): void {
    this.confirmDialog.open({
      question: deactivateQuestion(user.displayName),
      consequence: deactivateConsequence,
      verb: common.deactivate,
      destructive: true,
      request: () => this.api.deactivateUser(user.id),
      success: deactivateSuccess(user.displayName),
      done: () => this.users.reload(),
    });
  }

  /** 指派角色 in a dialog; after a save the list reloads in place, with its query. */
  protected assignRoles(user: User): void {
    this.dialogForm.open({
      title: assignRolesTitle(user.displayName),
      content: UserRolesDialog,
      // Only the id: the dialog loads the person afresh (UserRolesDialog).
      data: { id: user.id },
      saved: () => {
        this.message.success(savedMessage);
        this.users.reload();
      },
    });
  }

  // Changing the list means changing the URL; the query and the request follow.
  private show(query: UserListQuery, extras: NavigationExtras = {}): void {
    void this.router.navigate([], {
      ...extras,
      relativeTo: this.route,
      queryParams: toUrlParams(query, userListDefaults),
    });
  }
}
