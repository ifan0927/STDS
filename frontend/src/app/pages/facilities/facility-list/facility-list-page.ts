import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzSegmentedModule } from 'ng-zorro-antd/segmented';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';

import {
  lastPageIfPastEnd,
  oneOf,
  toUrlParams,
  UrlValue,
  wholeNumber,
} from '../../../core/list-query';
import { FilterWidth } from '../../../templates/list/filter-width';
import { List } from '../../../templates/list/list';
import { ListTable } from '../../../templates/list/list-table';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Category, FacilityQuery, facilityWalkthrough, Status } from './facility-walkthrough';

const defaults: FacilityQuery = { page: 1, pageSize: 20, q: '', category: null, status: null };
const categories: Record<Category, string> = { room: '房間設備', public: '公共設施' };
const statuses: Record<Status, string> = { active: '使用中', inactive: '已停用' };
const colors: Record<Status, string> = { active: 'success', inactive: 'default' };
const all = '全部';

@Component({
  selector: 'app-facility-list-page',
  imports: [
    FormsModule,
    NzButtonModule,
    NzFlexModule,
    NzInputModule,
    NzSegmentedModule,
    NzSelectModule,
    NzTableModule,
    NzTagModule,
    FilterWidth,
    List,
    ListTable,
    PageBody,
    PageFrame,
  ],
  templateUrl: './facility-list-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FacilityListPage {
  private readonly router = inject(Router);
  readonly page = input<UrlValue>();
  readonly q = input<UrlValue>();
  readonly category = input<UrlValue>();
  readonly status = input<UrlValue>();
  readonly walkthrough = input<UrlValue>();

  protected readonly categories = categories;
  protected readonly statuses = statuses;
  protected readonly colors = colors;
  protected readonly categoryOptions = Object.entries(categories).map(([value, label]) => ({
    value,
    label,
  }));
  protected readonly statusOptions = [
    { value: '', label: all },
    ...Object.entries(statuses).map(([value, label]) => ({ value, label })),
  ];

  protected readonly query = computed<FacilityQuery>(() => {
    const q = this.q();
    return {
      page: wholeNumber(this.page(), 1, Number.MAX_SAFE_INTEGER) ?? 1,
      pageSize: defaults.pageSize,
      q: typeof q === 'string' ? q : '',
      category: oneOf<Category>(this.category(), ['room', 'public']),
      status: oneOf<Status>(this.status(), ['active', 'inactive']),
    };
  });

  protected readonly result = rxResource({
    params: () => ({ query: this.query(), walkthrough: this.walkthrough() }),
    stream: ({ params }) => facilityWalkthrough.listFacilities(params.query, params.walkthrough),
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

  protected show(changes: Partial<FacilityQuery>, replaceUrl = false): void {
    const query = { ...this.query(), page: 1, ...changes };
    void this.router.navigate([], { queryParams: toUrlParams(query, defaults), replaceUrl });
  }

  protected clear(search: HTMLInputElement): void {
    search.value = '';
    this.show(defaults);
  }
}
