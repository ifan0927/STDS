import { Directive, inject, TemplateRef } from '@angular/core';

/**
 * Marks a list's table inside app-list: its header and its rows, as the
 * page would write them in nz-table.
 *
 *   <ng-container *appListTable>
 *     <thead><tr><th ...>名稱</th> ...</tr></thead>
 *     <tbody>
 *       @for (user of rows(); track user.id) { <tr><td>{{ user.displayName }}</td> ...</tr> }
 *     </tbody>
 *   </ng-container>
 *
 * The page loops over its own rows, so each cell is typed by them.
 */
@Directive({ selector: '[appListTable]' })
export class ListTable {
  readonly template = inject(TemplateRef);
}
