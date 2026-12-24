import {
  computed,
  contentChildren,
  Directive,
  effect,
  ElementRef,
  inject,
  input,
  signal,
  ViewContainerRef,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NzResizableDirective, NzResizeHandleComponent } from 'ng-zorro-antd/resizable';

import { PanelTable } from '../panel-table/panel-table';
import { List } from './list';

const widths = {
  person: 176,
  name: 320,
  phone: 224,
  status: 96,
  category: 96,
  date: 120,
  dateTime: 160,
  dateRange: 224,
  amount: 120,
  number: 96,
  code: 120,
  oneAction: 72,
  twoActions: 120,
  threeActions: 176,
  multipleTags: 176,
  shortText: 160,
  freeText: null,
};

@Directive({
  selector: 'th[appColumn]',
  hostDirectives: [NzResizableDirective],
  host: { '[style.width.px]': 'width()' },
})
export class ListColumn {
  readonly type = input.required<keyof typeof widths | ''>({ alias: 'appColumn' });
  readonly appColumnWidth = input<number>();
  private readonly row = inject(ListColumns);

  readonly header = inject<ElementRef<HTMLTableCellElement>>(ElementRef).nativeElement;
  readonly flexible = computed(
    (): boolean => this.type() === 'freeText' || this.row.lastFlexible() === this,
  );
  readonly minimum = computed(() => {
    const type = this.type();
    return type === 'oneAction' || type === 'twoActions' || type === 'threeActions'
      ? Math.max(widths[type], this.appColumnWidth() ?? 0)
      : 72;
  });

  constructor() {
    const container = inject(ViewContainerRef);
    const resize = inject(NzResizableDirective);
    effect((cleanup) => {
      if (this.row.last() === this) return;
      const handle = container.createComponent(NzResizeHandleComponent, {
        injector: container.injector,
      });
      handle.setInput('nzDirection', 'right');
      const element: HTMLElement = handle.location.nativeElement;
      // The handle captures the pointer. Keep its release click out of the sorter.
      element.addEventListener('click', (event) => event.stopPropagation());
      this.header.append(element);
      cleanup(() => handle.destroy());
    });

    resize.nzResizeStart.pipe(takeUntilDestroyed()).subscribe(() => this.row.start(this));
    resize.nzResize.pipe(takeUntilDestroyed()).subscribe(({ width }) => {
      if (width !== undefined) this.row.resize?.(width);
    });
  }

  protected width(): number | null {
    const type = this.type();
    return (
      this.row.adjustedWidth(this) ??
      (this.flexible() ? null : (this.appColumnWidth() ?? (type ? widths[type] : null)))
    );
  }
}

/**
 * In either fixed-layout table, leave free text (email, address, notes)
 * unsized. Otherwise let the last rendered header take the remaining space.
 *
 * <tr appListColumns><th appColumn="name">...</th><th appColumn="status">...</th></tr>
 */
@Directive({ selector: 'tr[appListColumns]', host: { '(window:resize)': 'resetOnWidthChange()' } })
export class ListColumns {
  private readonly columns = contentChildren(ListColumn);
  readonly lastFlexible = computed((): ListColumn | undefined => {
    const columns = this.columns();
    return columns.some((column) => column.type() === 'freeText') ? undefined : columns.at(-1);
  });
  readonly last = computed(() => this.columns().at(-1));
  private readonly adjusted = signal<number[]>([]);
  private windowWidth = window.innerWidth;
  resize?: (width: number) => void;

  constructor() {
    const table = inject(List, { optional: true }) ?? inject(PanelTable, { optional: true });
    // Row-dependent actions can disappear temporarily while loading or on an empty page.
    effect(() => {
      if (table?.loading() || table?.rows().length === 0) return;
      const count = this.adjusted().length;
      if (count && count !== this.columns().length) this.adjusted.set([]);
    });
  }

  adjustedWidth(column: ListColumn): number | undefined {
    const columns = this.columns();
    const widths = this.adjusted();
    return widths.length === columns.length ? widths[columns.indexOf(column)] : undefined;
  }

  start(column: ListColumn): void {
    const columns = this.columns();
    const index = columns.indexOf(column);
    const right = columns.slice(index + 1);
    const partner = right.find((cell) => cell.flexible()) ?? right[0];
    const other = columns.indexOf(partner);
    const initial = columns.map((cell) => cell.header.getBoundingClientRect().width);
    const total = initial[index] + initial[other];
    this.resize = (width) => {
      if (columns !== this.columns()) return;
      const next = Math.max(column.minimum(), Math.min(width, total - partner.minimum()));
      const adjusted = [...initial];
      adjusted[index] = next;
      adjusted[other] = total - next;
      this.adjusted.set(adjusted);
    };
  }

  protected resetOnWidthChange(): void {
    if (window.innerWidth !== this.windowWidth) {
      this.windowWidth = window.innerWidth;
      this.resize = undefined;
      this.adjusted.set([]);
    }
  }
}
