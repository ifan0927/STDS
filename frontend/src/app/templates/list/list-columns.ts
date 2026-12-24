import { computed, contentChildren, Directive, inject, input } from '@angular/core';

const widths = {
  person: 176,
  name: 320,
  phone: 224,
  status: 96,
  category: 96,
  date: 120,
  dateTime: 160,
  amount: 120,
  code: 120,
  oneAction: 72,
  twoActions: 120,
  threeActions: 176,
  roles: 176,
  facilityList: 160,
  freeText: null,
};

@Directive({
  selector: 'th[appColumn]',
  host: { '[style.width.px]': 'width()' },
})
export class ListColumn {
  readonly type = input.required<keyof typeof widths>({ alias: 'appColumn' });
  private readonly row = inject(ListColumns);

  protected width(): number | null {
    return this.row.lastFlexible() === this ? null : widths[this.type()];
  }
}

/**
 * In either fixed-layout table, leave free text (email, address, notes)
 * unsized. Otherwise let the last rendered header take the remaining space.
 *
 * <tr appListColumns><th appColumn="name">...</th><th appColumn="status">...</th></tr>
 */
@Directive({ selector: 'tr[appListColumns]' })
export class ListColumns {
  private readonly columns = contentChildren(ListColumn);
  readonly lastFlexible = computed(() => {
    const columns = this.columns();
    return columns.some((column) => column.type() === 'freeText') ? undefined : columns.at(-1);
  });
}
