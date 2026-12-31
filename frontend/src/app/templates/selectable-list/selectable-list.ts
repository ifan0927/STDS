import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  inject,
  input,
  linkedSignal,
  output,
  untracked,
  viewChild,
  viewChildren,
} from '@angular/core';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { ViewState } from '../../core/view-state';
import { ViewStateDisplay } from '../view-state/view-state';

export interface SelectableItem {
  id: string;
  text: string;
  secondary?: string;
  group?: { id: string; name: string };
  status?: { text: string; color: 'success' | 'warning' | 'error' | 'processing' | 'default' };
}

interface Section {
  group?: SelectableItem['group'];
  start: number;
  items: SelectableItem[];
}

/**
 * Single selection inside a left-hand panel. The page supplies ordered items,
 * owns the selection and handles searches. Project filters with listFilters.
 * Omit searchLabel to hide the search input.
 */
@Component({
  selector: 'app-selectable-list',
  imports: [NzInputModule, NzTagModule, NzTypographyModule, ViewStateDisplay],
  templateUrl: './selectable-list.html',
  styleUrl: './selectable-list.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SelectableList {
  readonly label = input.required<string>();
  readonly items = input.required<readonly SelectableItem[]>();
  readonly selectedId = input<string | null>(null);
  // Use a stable key when refreshed data can change the selected item's ID.
  readonly revealKey = input<string>();
  readonly selectedIdChange = output<string>();
  readonly searchLabel = input<string>();
  readonly searchChange = output<string>();
  readonly loadingText = input.required<string>();
  readonly emptyText = input.required<string>();
  readonly loading = input(false);
  readonly error = input<string>();

  protected readonly state = computed<ViewState>(() => {
    if (this.loading()) return { kind: 'loading' };
    const message = this.error();
    if (message !== undefined) return { kind: 'error', message };
    return this.items().length ? { kind: 'ready' } : { kind: 'empty', title: this.emptyText() };
  });

  // Split adjacent runs so a repeated group never moves rows past another group.
  protected readonly sections = computed(() => {
    const sections: Section[] = [];
    this.items().forEach((item, start) => {
      const last = sections.at(-1);
      if (last && last.group?.id === item.group?.id) last.items.push(item);
      else sections.push({ group: item.group, start, items: [item] });
    });
    return sections;
  });

  private readonly list = viewChild<ElementRef<HTMLElement>>('list');
  private readonly rows = viewChildren<ElementRef<HTMLElement>>('row');
  private readonly selected = computed(() =>
    this.items().findIndex((item) => item.id === this.selectedId()),
  );
  protected readonly focused = linkedSignal<readonly SelectableItem[], number | null>({
    source: () => (this.state().kind === 'ready' ? this.items() : []),
    computation: (items, previous) => {
      if (previous?.value == null) return null;
      const id = previous.source[previous.value].id;
      const index = items.findIndex((item) => item.id === id);
      return index < 0 ? null : index;
    },
  });
  protected pressed: HTMLElement | null = null;
  private renderedItems?: readonly SelectableItem[];
  private lastSearch = '';
  protected readonly tabStop = computed(() => this.focused() ?? Math.max(0, this.selected()));
  private timer?: ReturnType<typeof setTimeout>;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
    let revealed: string | undefined;
    afterRenderEffect(() => {
      this.renderedItems = this.items();
      const rows = this.rows();
      // Regrouping may replace the focused DOM node even when its ID survives.
      const index = untracked(this.focused);
      const row = rows[this.selected()];
      // A data refresh must not pull the user back to the selected row.
      const id = row ? (this.revealKey() ?? this.items()[this.selected()].id) : undefined;
      const changed = id !== revealed;
      revealed = id;
      if (index !== null && rows[index]) {
        rows[index].nativeElement.focus({ preventScroll: true });
        return;
      }
      if (row && changed) this.reveal(row.nativeElement);
    });
  }

  private readonly query = viewChild<ElementRef<HTMLInputElement>>('query');

  setSearch(value: string): void {
    clearTimeout(this.timer);
    this.lastSearch = value.trim();
    const query = this.query();
    if (query) query.nativeElement.value = value;
  }

  protected type(value: string, event?: Event): void {
    clearTimeout(this.timer);
    if (event instanceof InputEvent && event.isComposing) return;
    const query = value.trim();
    if (query !== this.lastSearch) {
      this.timer = setTimeout(() => this.emitSearch(query), 300);
    }
  }

  private emitSearch(query: string): void {
    this.lastSearch = query;
    this.searchChange.emit(query);
  }

  protected submit(event: KeyboardEvent, value: string): void {
    if (event.key !== 'Enter' || event.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    clearTimeout(this.timer);
    this.emitSearch(value.trim());
  }

  protected focus(index: number, row: HTMLElement): void {
    this.focused.set(index);
    if (this.pressed !== row) this.reveal(row);
  }

  protected blur(): void {
    // Chromium blurs a row synchronously when Angular removes it during a refresh.
    // In that case the ID lookup above decides whether focus survives.
    if (this.renderedItems === this.items()) this.focused.set(null);
  }

  protected move(event: KeyboardEvent, index: number): void {
    const last = this.rows().length - 1;
    let target: number;
    switch (event.key) {
      case 'ArrowUp':
        target = Math.max(0, index - 1);
        break;
      case 'ArrowDown':
        target = Math.min(last, index + 1);
        break;
      case 'Home':
        target = 0;
        break;
      case 'End':
        target = last;
        break;
      case 'Enter':
      case ' ':
        event.preventDefault();
        this.selectedIdChange.emit(this.items()[index].id);
        return;
      default:
        return;
    }
    event.preventDefault();
    this.rows()[target].nativeElement.focus({ preventScroll: true });
  }

  // Only scroll the list. Its positioned box is the offset parent for all rows.
  private reveal(row: HTMLElement): void {
    const list = this.list()!.nativeElement;
    const header = row.parentElement?.querySelector<HTMLElement>('.heading');
    const top = row.offsetTop - (header?.offsetHeight ?? 0);
    const bottom = row.offsetTop + row.offsetHeight;
    if (top < list.scrollTop) list.scrollTop = top;
    else if (bottom > list.scrollTop + list.clientHeight)
      list.scrollTop = bottom - list.clientHeight;
  }
}
