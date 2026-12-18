import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * Panels side by side: a row of 24 columns, 24px between its items in both
 * directions, the same distance the page frame keeps between blocks.
 *
 *   <app-grid>
 *     <app-grid-item [span]="8"><app-panel title="房間">...</app-panel></app-grid-item>
 *     <app-grid-item [span]="16"><app-panel title="租約">...</app-panel></app-grid-item>
 *   </app-grid>
 *
 * Items that do not fit the row wrap to the next. Items of one row are as
 * tall as the tallest. When the grid itself is narrower than 880px every item
 * takes a whole row.
 */
@Component({
  selector: 'app-grid',
  template: '<ng-content />',
  styleUrl: './grid.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Grid {}
