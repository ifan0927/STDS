import { PartyWalkthrough } from '../party-walkthrough';
import { map } from 'rxjs';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzSegmentedModule } from 'ng-zorro-antd/segmented';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';

import { LeasingService } from '../../../api/generated/client';
import { ListPartiesSort, PartyCategory } from '../../../api/generated/client/model';
import * as contract from '../../../api/generated/zod/leasing/leasing.zod';
import { pageNames, common } from '../../../core/shared-text';
import {
  atMost,
  lastPageIfPastEnd,
  oneOf,
  toUrlParams,
  UrlValue,
  wholeNumber,
} from '../../../core/list-query';
import { CurrentUser } from '../../../core/current-user';
import { FilterWidth } from '../../../templates/list/filter-width';
import { List } from '../../../templates/list/list';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';

interface PartyQuery {
  page: number;
  pageSize: number;
  q: string;
  category: PartyCategory | null;
  sort: ListPartiesSort;
}

const categories: Record<PartyCategory, string> = { person: '個人', company: '公司' };
const defaults: PartyQuery = {
  page: contract.listPartiesQueryPageDefault,
  pageSize: contract.listPartiesQueryPageSizeDefault,
  q: '',
  category: null,
  sort: contract.listPartiesQuerySortDefault,
};

@Component({
  selector: 'app-party-list-page',
  imports: [
    FormsModule,
    NzIconModule,
    RowActions,
    NzButtonModule,
    NzFlexModule,
    NzInputModule,
    NzSegmentedModule,
    NzTableModule,
    FilterWidth,
    List,
    ListColumn,
    ListColumns,
    ListTable,
    PageBody,
    PageFrame,
  ],
  templateUrl: './party-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartyListPage {
  protected readonly pageNames = pageNames;
  protected readonly common = common;
  private readonly walkthrough = inject(PartyWalkthrough);
  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);
  protected readonly currentUser = inject(CurrentUser);
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;

  readonly page = input<UrlValue>();
  readonly q = input<UrlValue>();
  readonly category = input<UrlValue>();
  readonly sort = input<UrlValue>();

  protected readonly sortDirections: NzTableSortOrder[] = ['ascend', 'descend'];
  protected readonly categories = categories;
  protected readonly categoryOptions = [
    { label: common.all, value: '' },
    ...Object.entries(categories).map(([value, label]) => ({ value, label })),
  ];

  protected readonly searchMaxLength = contract.listPartiesQueryQMax;
  protected readonly query = computed<PartyQuery>(() => ({
    page:
      wholeNumber(
        this.page(),
        contract.listPartiesQueryPageMin,
        contract.listPartiesQueryPageMax,
      ) ?? defaults.page,
    pageSize: defaults.pageSize,
    q: atMost(this.q(), this.searchMaxLength) ?? '',
    category: oneOf(this.category(), Object.values(PartyCategory)),
    sort: oneOf(this.sort(), Object.values(ListPartiesSort)) ?? defaults.sort,
  }));

  protected readonly result = rxResource({
    params: () => (this.forbidden ? undefined : this.query()),
    stream: ({ params: { page, pageSize, sort, q, category } }) =>
      this.api
        .listParties({
          page,
          pageSize,
          sort,
          ...(q ? { q } : {}),
          ...(category ? { category } : {}),
        })
        .pipe(map((result) => this.walkthrough.list(result, q, category))),
  });
  protected readonly editAction = 'leasing.party.update';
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
    void this.router.navigate(['/parties', ...segments], { queryParamsHandling: 'preserve' });
  }

  protected sortByName(order: string | null): void {
    if (order !== null) {
      this.show({ sort: order === 'descend' ? '-name' : 'name' });
    }
  }

  protected show(changes: Partial<PartyQuery>, replaceUrl = false): void {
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
