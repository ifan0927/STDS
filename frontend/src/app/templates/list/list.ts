import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  contentChild,
  input,
  output,
} from '@angular/core';
import { NzTableModule } from 'ng-zorro-antd/table';

import { common } from '../../core/shared-text';
import { errorState } from '../../core/view-state';
import { Panel } from '../panel/panel';
import { ViewStateDisplay } from '../view-state/view-state';
import { ListTable } from './list-table';

/**
 * A list the backend pages and sorts, in a page's body: the filters, then
 * a table of one page of records.
 *
 * - `listFilters` (attribute on a projected element): the conditions above
 *   the table.
 * - `*appListTable` (ListTable): the table's header and rows, required.
 *   The page writes the header cells (sorting with nzSortFn, nzSortOrder
 *   and nzSortOrderChange on `th`) and the row cells, so feature columns
 *   stay in the page.
 *
 * States: while loading, the table's own overlay over the current rows;
 * with no rows, `emptyText` in the table; when loading failed (not
 * permitted included), the failure (errorState) in place of the table. The
 * filters always stay, so the conditions can always change.
 */
@Component({
  selector: 'app-list',
  imports: [NgTemplateOutlet, NzTableModule, Panel, ViewStateDisplay],
  templateUrl: './list.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class List {
  /** The loaded page's records; the page's table shows them. */
  readonly rows = input.required<readonly unknown[]>();
  /** How many records match, on all pages. */
  readonly total = input.required<number>();
  readonly page = input.required<number>();
  readonly pageSize = input.required<number>();
  /** Whether a request is in flight: the resource's isLoading(). */
  readonly loading = input.required<boolean>();
  /** Why loading failed: the resource's error(); undefined when it did not. */
  readonly error = input.required<unknown>();
  /** What the table says when no record matches, e.g. 沒有符合條件的人員. */
  readonly emptyText = input.required<string>();
  /** The page the person picked; the page puts it in the URL. */
  readonly pageChange = output<number>();

  protected readonly table = contentChild.required(ListTable);
  /**
   * The table's text when it has no rows. During the first load there are
   * none yet either, and `emptyText` would claim that nothing matches.
   */
  protected readonly noResult = computed(() =>
    this.loading() ? common.loading : this.emptyText(),
  );
  /** What to show in place of the table; null while the table shows. */
  protected readonly failure = computed(() => {
    const error = this.error();
    return error === undefined ? null : errorState(error);
  });
}
