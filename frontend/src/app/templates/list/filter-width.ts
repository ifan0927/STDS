import { Directive, input } from '@angular/core';

const widths = { sm: 160, md: 240, lg: 320 } as const;

/**
 * The width of one condition in a list's filters, so pages need no CSS:
 * `sm` 160px (a select, a date), `md` 240px (a search box), `lg` 320px (a
 * date range, a long select).
 *
 *   <nz-input-search appFilterWidth="md" ...>
 */
@Directive({
  selector: '[appFilterWidth]',
  host: { '[style.width.px]': 'px()', '[style.flex]': '"none"' },
})
export class FilterWidth {
  readonly size = input.required<keyof typeof widths>({ alias: 'appFilterWidth' });
  protected px(): number {
    return widths[this.size()];
  }
}
