import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule, provideNzIconsPatch } from 'ng-zorro-antd/icon';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzSegmentedModule } from 'ng-zorro-antd/segmented';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { pageNames, common } from '../../../core/shared-text';
import { LeasingService } from '../../../api/generated/client';
import {
  Facility,
  FacilityCategory,
  FacilityStatus,
  ListFacilitiesSort,
} from '../../../api/generated/client/model';
import * as contract from '../../../api/generated/zod/leasing/leasing.zod';
import {
  atMost,
  lastPageIfPastEnd,
  oneOf,
  toUrlParams,
  UrlValue,
  wholeNumber,
} from '../../../core/list-query';
import { CurrentUser } from '../../../core/current-user';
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
import { categories, statuses } from '../facility-labels';
import { FacilityRenameDialog } from '../facility-rename/facility-rename-dialog';

const renameTitle = (name: string) => `改名：${name}` as const;
const statusActions = [
  { permission: 'leasing.facility.deactivate', verb: common.deactivate, disable: true },
  { permission: 'leasing.facility.restore', verb: common.restore, disable: false },
] as const;
type StatusAction = (typeof statusActions)[number];

function confirmation(name: string, { verb, disable }: StatusAction) {
  return {
    verb,
    question: `確定要${verb} ${name} 嗎？`,
    consequence: disable
      ? '停用後不能再勾選這項設施，已勾選的不受影響。'
      : '停用後不能再勾選這項設施，已勾選的不受影響，恢復後可再次勾選。',
    success: `已${verb} ${name}`,
    destructive: disable,
  } as const;
}

interface FacilityQuery {
  page: number;
  pageSize: number;
  sort: ListFacilitiesSort;
  q: string;
  category: FacilityCategory | null;
  status: FacilityStatus | null;
}

const defaults: FacilityQuery = {
  page: contract.listFacilitiesQueryPageDefault,
  pageSize: contract.listFacilitiesQueryPageSizeDefault,
  sort: contract.listFacilitiesQuerySortDefault,
  q: '',
  category: null,
  status: null,
};
const colors: Record<FacilityStatus, string> = { active: 'success', inactive: 'default' };

@Component({
  selector: 'app-facility-list-page',
  imports: [
    FormsModule,
    RouterLink,
    NzIconModule,
    NzModalModule,
    RowActions,
    NzButtonModule,
    NzFlexModule,
    NzInputModule,
    NzSegmentedModule,
    NzSelectModule,
    NzTableModule,
    NzTagModule,
    FilterWidth,
    List,
    ListColumn,
    ListColumns,
    ListTable,
    PageBody,
    PageFrame,
  ],
  providers: [ConfirmDialog, DialogForm, provideNzIconsPatch([PlusOutline])],
  templateUrl: './facility-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FacilityListPage {
  protected readonly pageNames = pageNames;
  protected readonly common = common;

  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);
  protected readonly currentUser = inject(CurrentUser);
  private readonly dialog = inject(DialogForm);
  private readonly confirm = inject(ConfirmDialog);
  private readonly message = inject(NzMessageService);
  protected readonly hasActions = computed(() =>
    this.rows().some(
      (item) =>
        item.allowedActions.includes('leasing.facility.rename') ||
        statusActions.some((action) => item.allowedActions.includes(action.permission)),
    ),
  );
  protected readonly statusActions = statusActions;

  protected rename(item: Facility) {
    this.dialog.open({
      title: renameTitle(item.name),
      content: FacilityRenameDialog,
      data: item,
      saved: () => {
        this.message.success(savedMessage);
        this.result.reload();
      },
    });
  }

  protected changeStatus(item: Facility, action: StatusAction) {
    this.confirm.open({
      ...confirmation(item.name, action),
      request: () =>
        action.disable ? this.api.deactivateFacility(item.id) : this.api.restoreFacility(item.id),
      done: () => this.result.reload(),
    });
  }

  readonly page = input<UrlValue>();
  readonly q = input<UrlValue>();
  readonly category = input<UrlValue>();
  readonly status = input<UrlValue>();
  readonly pageSize = input<UrlValue>();
  readonly sort = input<UrlValue>();

  protected readonly searchMaxLength = contract.listFacilitiesQueryQMax;
  protected readonly sortDirections: NzTableSortOrder[] = ['ascend', 'descend'];

  protected readonly categories = categories;
  protected readonly statuses = statuses;
  protected readonly colors = colors;
  protected readonly categoryOptions = Object.entries(categories).map(([value, label]) => ({
    value,
    label,
  }));
  protected readonly statusOptions = [
    { value: '', label: common.all },
    ...Object.entries(statuses).map(([value, label]) => ({ value, label })),
  ];

  protected readonly query = computed<FacilityQuery>(() => ({
    page:
      wholeNumber(
        this.page(),
        contract.listFacilitiesQueryPageMin,
        contract.listFacilitiesQueryPageMax,
      ) ?? defaults.page,
    pageSize:
      wholeNumber(
        this.pageSize(),
        contract.listFacilitiesQueryPageSizeMin,
        contract.listFacilitiesQueryPageSizeMax,
      ) ?? defaults.pageSize,
    sort: oneOf(this.sort(), Object.values(ListFacilitiesSort)) ?? defaults.sort,
    q: atMost(this.q(), this.searchMaxLength) ?? '',
    category: oneOf(this.category(), Object.values(FacilityCategory)),
    status: oneOf(this.status(), Object.values(FacilityStatus)),
  }));

  protected readonly result = rxResource({
    params: () => this.query(),
    stream: ({ params: { page, pageSize, sort, q, category, status } }) =>
      this.api.listFacilities({
        page,
        pageSize,
        sort,
        ...(q ? { q } : {}),
        ...(category ? { category } : {}),
        ...(status ? { status } : {}),
      }),
  });
  protected readonly rows = computed(() =>
    this.result.hasValue() ? this.result.value().items : [],
  );
  protected readonly total = computed(() =>
    this.result.hasValue() ? this.result.value().total : 0,
  );

  constructor() {
    effect(() => {
      const last = this.result.hasValue()
        ? lastPageIfPastEnd(this.query(), this.result.value())
        : null;
      if (last !== null) {
        this.show({ page: last }, true);
      }
    });
  }

  protected readonly sortOrder = computed(() => {
    const sort = this.query().sort;
    return sort === 'name' ? 'ascend' : sort === '-name' ? 'descend' : null;
  });

  protected sortByName(order: string | null): void {
    if (order !== null) {
      this.show({ sort: order === 'descend' ? '-name' : 'name' });
    }
  }

  protected show(changes: Partial<FacilityQuery>, replaceUrl = false): void {
    const query = { ...this.query(), page: 1, ...changes };
    void this.router.navigate([], { queryParams: toUrlParams(query, defaults), replaceUrl });
  }

  protected applySearch(search: HTMLInputElement): void {
    this.show({ q: search.value.trim() });
  }

  protected clear(search: HTMLInputElement): void {
    search.value = '';
    this.show(defaults);
  }
}
