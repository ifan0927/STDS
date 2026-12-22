import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, contentChild, input } from '@angular/core';
import { NzTableModule } from 'ng-zorro-antd/table';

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
  imports: [NgTemplateOutlet, NzTableModule],
  templateUrl: './panel-table.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PanelTable {
  readonly rows = input.required<readonly unknown[]>();
  readonly emptyText = input.required<string>();

  protected readonly table = contentChild.required(ListTable);
}
