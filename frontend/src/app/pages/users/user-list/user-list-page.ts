import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, NavigationExtras, Router, RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule, NzModalService } from 'ng-zorro-antd/modal';
import { NzSegmentedModule, NzSegmentedOption } from 'ng-zorro-antd/segmented';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';

import { PlatformService } from '../../../api/generated/client';
import type { User, UserAction, UserStatus } from '../../../api/generated/client/model';
import { listUsersQueryQMax } from '../../../api/generated/zod/platform/platform.zod';
import { CurrentUser } from '../../../core/current-user';
import { formatDateTime } from '../../../core/format';
import { readProblem } from '../../../core/problem';
import { errorState } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import {
  readSort,
  readUserListQuery,
  toRequestParams,
  toUrlParams,
  UrlValue,
  UserListQuery,
} from './user-list-query';
import { userStatusLabels } from './user-status-labels';

/** The columns the backend can sort by (the contract's `sort` values, without `-`). */
type SortColumn = 'displayName' | 'email' | 'createdAt';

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
    NzModalModule,
    NzSegmentedModule,
    NzTableModule,
    PageBody,
    PageFrame,
    ViewStateDisplay,
  ],
  templateUrl: './user-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserListPage {
  private readonly api = inject(PlatformService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly modal = inject(NzModalService);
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
  // The status filter: 全部 (no filter, '') and each status.
  protected readonly statusOptions: NzSegmentedOption[] = [
    { label: '全部', value: '' },
    ...Object.entries(userStatusLabels).map(([value, label]) => ({ label, value })),
  ];
  // Sortable headers switch between these two; see sortBy.
  protected readonly sortDirections: NzTableSortOrder[] = ['ascend', 'descend'];
  protected readonly formatDateTime = formatDateTime;
  protected readonly errorState = errorState;
  /** The search box's maxlength, from the contract. */
  protected readonly searchMaxLength = listUsersQueryQMax;

  constructor() {
    // A page past the end, e.g. after deactivating the only person on the
    // last page of a filtered list: show the new last page rather than
    // 沒有符合條件的人員 for a list that has people (with no one at all,
    // total 0, that message is right). Replacing the URL keeps Back from
    // returning to the empty page.
    effect(() => {
      if (!this.users.hasValue()) {
        return;
      }
      const { items, total } = this.users.value();
      const { page, pageSize } = this.query();
      const lastPage = Math.ceil(total / pageSize);
      if (items.length === 0 && total > 0 && page > lastPage) {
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
    return user.roles.map((code) => this.roleNames()?.get(code) ?? code).join('、');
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
    this.modal.confirm({
      nzTitle: `確定要停用 ${user.displayName} 嗎？`,
      nzContent: '停用後此人會立即被登出。',
      nzOkText: '停用',
      nzOkDanger: true,
      nzCancelText: '取消',
      nzOnOk: () => this.deactivate(user),
    });
  }

  private deactivate(user: User): void {
    this.api.deactivateUser(user.id).subscribe({
      next: () => {
        this.message.success(`已停用 ${user.displayName}`);
        this.users.reload();
      },
      error: (error: unknown) => this.message.error(readProblem(error).message),
    });
  }

  // Changing the list means changing the URL; the query and the request follow.
  private show(query: UserListQuery, extras: NavigationExtras = {}): void {
    void this.router.navigate([], {
      ...extras,
      relativeTo: this.route,
      queryParams: toUrlParams(query),
    });
  }
}
