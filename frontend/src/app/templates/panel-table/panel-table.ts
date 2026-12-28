import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, contentChild, input } from '@angular/core';
import { NzTableModule } from 'ng-zorro-antd/table';

import { common } from '../../core/shared-text';
import { errorState } from '../../core/view-state';
import { ViewStateDisplay } from '../view-state/view-state';
import { ListTable } from '../list/list-table';

/**
 * All detail rows of one record, inside an app-panel. Put one optional
 * small link button in the panel's *appPanelActions.
 *
 * Supply the header and body in *appListTable, looping over the same rows
 * passed here. Use the list's column widths, numeric alignment, status tags
 * and app-row-actions (up to three visible actions).
 */
@Component({
  selector: 'app-panel-table',
  imports: [NgTemplateOutlet, NzTableModule, ViewStateDisplay],
  host: { style: 'display: block; max-height: 535px; overflow-y: auto' },
  templateUrl: './panel-table.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PanelTable {
  readonly rows = input.required<readonly unknown[]>();
  readonly loading = input.required<boolean>();
  readonly error = input.required<unknown>();
  readonly emptyText = input.required<string>();

  protected readonly table = contentChild.required(ListTable);
  protected readonly noResult = computed(() =>
    this.loading() ? common.loading : this.emptyText(),
  );
  /** What to show in place of the table; null while the table shows. */
  protected readonly failure = computed(() => {
    const error = this.error();
    return error === undefined ? null : errorState(error);
  });
}
