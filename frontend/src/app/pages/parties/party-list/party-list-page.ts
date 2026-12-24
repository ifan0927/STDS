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

import { pageNames, common } from '../../../core/shared-text';
import {
  lastPageIfPastEnd,
  oneOf,
  toUrlParams,
  UrlValue,
  wholeNumber,
} from '../../../core/list-query';
import { CurrentUser } from '../../../core/current-user';
import { FilterWidth } from '../../../templates/list/filter-width';
import { List } from '../../../templates/list/list';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { PartyCategory, PartyQuery, PartyWalkthrough } from './party-list.walkthrough';

const categories: Record<PartyCategory, string> = { person: '個人', company: '公司' };
const defaults: PartyQuery = { page: 1, pageSize: 20, q: '', category: null, sort: 'name' };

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
  private readonly api = inject(PartyWalkthrough);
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

  protected readonly query = computed<PartyQuery>(() => {
    const q = this.q();
    return {
      page: wholeNumber(this.page(), 1, Number.MAX_SAFE_INTEGER) ?? defaults.page,
      pageSize: defaults.pageSize,
      q: typeof q === 'string' ? q : '',
      category: oneOf(this.category(), ['person', 'company'] as const),
      sort: this.sort() === '-name' ? '-name' : 'name',
    };
  });

  protected readonly result = rxResource({
    params: () => (this.forbidden ? undefined : this.query()),
    stream: ({ params }) => this.api.listParties(params),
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
    return sort === 'name' ? 'ascend' : sort === '-name' ? 'descend' : null;
  });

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
