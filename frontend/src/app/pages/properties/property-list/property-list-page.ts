import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { NzSegmentedModule } from 'ng-zorro-antd/segmented';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';

import { LeasingService } from '../../../api/generated/client';
import { ListPropertiesSort, PropertyStatus } from '../../../api/generated/client/model';
import * as contract from '../../../api/generated/zod/leasing/leasing.zod';
import { pageNames, common } from '../../../core/shared-text';
import {
  lastPageIfPastEnd,
  oneOf,
  toUrlParams,
  UrlValue,
  wholeNumber,
} from '../../../core/list-query';
import { CurrentUser } from '../../../core/current-user';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { List } from '../../../templates/list/list';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';

interface PropertyQuery {
  page: number;
  pageSize: number;
  status: PropertyStatus | null;
  sort: ListPropertiesSort;
}

const statuses: Record<PropertyStatus, { label: string; color: string }> = {
  managed: { label: '代管中', color: 'success' },
  ended: { label: '已結束代管', color: 'default' },
};
const defaults: PropertyQuery = {
  page: contract.listPropertiesQueryPageDefault,
  pageSize: contract.listPropertiesQueryPageSizeDefault,
  status: null,
  sort: contract.listPropertiesQuerySortDefault,
};

@Component({
  selector: 'app-property-list-page',
  imports: [
    FormsModule,
    NzIconModule,
    RowActions,
    NzButtonModule,
    NzFlexModule,
    NzTagModule,
    NzSegmentedModule,
    NzTableModule,
    ListColumn,
    ListColumns,
    List,
    ListTable,
    PageBody,
    PageFrame,
  ],
  templateUrl: './property-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyListPage {
  protected readonly pageNames = pageNames;
  protected readonly common = common;
  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);
  protected readonly currentUser = inject(CurrentUser);
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;

  readonly page = input<UrlValue>();
  readonly status = input<UrlValue>();
  readonly sort = input<UrlValue>();

  protected readonly sortDirections: NzTableSortOrder[] = ['ascend', 'descend'];
  protected readonly statuses = statuses;
  protected readonly statusOptions = [
    { label: common.all, value: '' },
    ...Object.entries(statuses).map(([value, { label }]) => ({ value, label })),
  ];

  protected readonly query = computed<PropertyQuery>(() => {
    return {
      page:
        wholeNumber(
          this.page(),
          contract.listPropertiesQueryPageMin,
          contract.listPropertiesQueryPageMax,
        ) ?? defaults.page,
      pageSize: defaults.pageSize,
      status: oneOf(this.status(), Object.values(PropertyStatus)),
      sort: oneOf(this.sort(), Object.values(ListPropertiesSort)) ?? defaults.sort,
    };
  });

  protected readonly result = rxResource({
    params: () => (this.forbidden ? undefined : this.query()),
    stream: ({ params: { page, pageSize, status, sort } }) =>
      this.api.listProperties({ page, pageSize, sort, ...(status ? { status } : {}) }),
  });
  protected readonly editAction = 'leasing.property.update';
  protected readonly hasActions = computed(() =>
    this.rows().some((item) => item.allowedActions.includes(this.editAction)),
  );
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
    return sort === 'name' ? 'ascend' : 'descend';
  });

  protected open(...segments: string[]): void {
    void this.router.navigate(['/properties', ...segments], { queryParamsHandling: 'preserve' });
  }

  protected sortByName(order: string | null): void {
    if (order !== null) {
      this.show({ sort: order === 'descend' ? '-name' : 'name' });
    }
  }

  protected show(changes: Partial<PropertyQuery>, replaceUrl = false): void {
    const query = { ...this.query(), page: 1, ...changes };
    void this.router.navigate([], { queryParams: toUrlParams(query, defaults), replaceUrl });
  }
}
