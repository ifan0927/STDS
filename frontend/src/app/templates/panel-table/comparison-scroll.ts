import { Directive } from '@angular/core';

/** Leave room below the comparison for the total and the paid-period notice. */
@Directive({
  selector: 'app-panel-table[appComparisonScroll]',
  host: { '[style.max-height.px]': '420' },
})
export class ComparisonScroll {}

@Directive({
  selector: 'thead[appStickyHeader]',
  host: { style: 'position: sticky; top: 0; z-index: 1' },
})
export class StickyHeader {}

@Directive({
  selector: 'time[appComparisonDate]',
  host: { style: 'white-space: nowrap' },
})
export class ComparisonDate {}
