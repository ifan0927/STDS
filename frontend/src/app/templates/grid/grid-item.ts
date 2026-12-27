import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * How many of an app-grid's 24 columns an item takes. Only these, so pages
 * divide a row the same few ways: halves (12), thirds (8, 16), quarters
 * (6, 18), or the whole row (24).
 */
export type GridSpan = 6 | 8 | 12 | 16 | 18 | 24;

/** One item of an app-grid; holds one or two panels (or one list). */
@Component({
  selector: 'app-grid-item',
  template: '<ng-content />',
  styleUrl: './grid-item.css',
  host: { '[style.--span]': 'span()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GridItem {
  readonly span = input.required<GridSpan>();
}
