import type { ListWorkbenchRowsView as View } from '../../../api/generated/client/model';
import {
  Directive,
  ElementRef,
  computed,
  inject,
  input,
  effect,
  signal,
  viewChild,
} from '@angular/core';
import type { NgModel } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { workbenchSelection } from './workbench-selection';
import { workbenchSearch } from './workbench-search';
import { UrlValue } from '../../../core/list-query';
import { SelectableList } from '../../../templates/selectable-list/selectable-list';
import { rowId } from './workbench-items';
import { workbenchScope } from './workbench-scope';
import { workbenchRows } from './workbench-rows';

@Directive()
export abstract class WorkbenchList {
  abstract readonly panel: { canSwitch(): boolean; trySwitch(): boolean };
  readonly property = input<UrlValue>();
  readonly view = input<UrlValue>();
  readonly lease = input<UrlValue>();
  readonly room = input<UrlValue>();
  readonly tab = input<UrlValue>();

  readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  protected readonly router = inject(Router);

  private readonly picker = workbenchScope(this.property, this.forbidden);
  readonly properties = this.picker.properties;
  readonly options = this.picker.options;
  readonly propertyId = this.picker.propertyId;
  readonly allShown = this.picker.allShown;

  private readonly list = viewChild(SelectableList);
  private readonly pending = signal<'search' | 'navigation' | null>(null);
  private readonly history = workbenchSearch(this.list, () => this.pending.set(null));
  readonly search = this.history.search;

  private readonly rows = workbenchRows(this.picker, this.view, this.search);
  readonly views = this.rows.views;
  readonly current = this.rows.current;
  readonly scopeRooms = this.rows.scopeRooms;
  readonly filteredRooms = this.rows.filteredRooms;
  readonly searchRooms = this.rows.searchRooms;
  readonly left = this.rows.left;

  protected readonly selection = workbenchSelection(
    this.room,
    this.lease,
    () => (this.scopeRooms.list.hasValue() ? this.scopeRooms.list.value() : undefined),
    this.rows.roomList,
  );
  readonly selected = this.selection.selected;
  readonly selectedId = this.selection.selectedId;
  protected readonly listLoading = computed(
    () =>
      this.properties.isLoading() ||
      this.scopeRooms.list.isLoading() ||
      this.selection.other.isLoading(),
  );
  protected readonly listFailed = computed(() =>
    Boolean(
      this.properties.error() || this.scopeRooms.list.error() || this.selection.other.error(),
    ),
  );

  private readonly viewFilter = viewChild('viewFilter', {
    read: ElementRef<HTMLElement>,
  });

  constructor() {
    // Stop native radio selection and segmented animation before either starts.
    effect((cleanup) => {
      const filter = this.viewFilter()?.nativeElement;
      if (!filter) return;
      const guard = (event: Event) => {
        if (event instanceof KeyboardEvent && !event.key.startsWith('Arrow')) return;
        if (event.type === 'click' && event.target instanceof Element) {
          const option = event.target.closest('label');
          if (!option || (!this.search() && option.querySelector('[aria-selected=true]'))) return;
        }
        if (this.panel.trySwitch()) return;
        event.preventDefault();
        event.stopPropagation();
      };
      filter.addEventListener('click', guard, true);
      filter.addEventListener('keydown', guard, true);
      cleanup(() => {
        filter.removeEventListener('click', guard, true);
        filter.removeEventListener('keydown', guard, true);
      });
    });

    effect(() => {
      const change = this.pending();
      if (!change || this.left().loading) return;
      // A legacy URL needs the earliest lease only if the room itself is still listed.
      if (this.listLoading() && !this.lease() && !this.selection.picked() && this.selected())
        return;
      this.pending.set(null);
      if (this.left().error || !this.room()) return;
      if (this.left().items.some((item) => item.id === this.selectedId())) return;
      void this.router.navigate([], {
        queryParamsHandling: 'merge',
        queryParams: { room: null, lease: null, tab: null },
        replaceUrl: change === 'navigation',
      });
    });
  }

  private beginChange() {
    this.history.remember();
    this.selection.picked.set(this.selected());
    this.pending.set(null);
  }

  protected readonly selectTab = this.history.selectTab;
  protected readonly selectLease = this.history.selectLease;

  selectSearch(text: string) {
    if (text === this.search()) return;
    if (!this.panel.trySwitch()) {
      this.list()?.setSearch(this.search());
      return;
    }
    this.beginChange();
    if (this.tab()) this.selectTab(null);
    this.search.set(text);
    this.pending.set('search');
  }

  selectView(view: View): void {
    if (!this.search() && view === this.current().value) return;
    if (!this.panel.trySwitch()) return;
    this.beginChange();
    this.history.restore('');
    this.navigate({ view });
  }

  selectProperty(property: string, model?: NgModel): void {
    const current = this.allShown() ? '' : this.propertyId();
    if (property === current) return;
    if (!this.panel.trySwitch()) {
      // Let NgModel update its comparison value too. The restored value returns above.
      model?.control.setValue(current);
      return;
    }
    this.beginChange();
    this.navigate({ property: property || null });
  }

  private navigate(queryParams: { property?: string | null; view?: View }) {
    const params = {
      property: this.property(),
      view: this.view(),
      lease: this.lease(),
      room: this.room(),
      ...queryParams,
    };
    void this.router.navigate([], { queryParams: params }).then((changed) => {
      this.pending.set(changed ? 'navigation' : 'search');
    });
  }

  selectRoom(id: string): void {
    if (id === this.selectedId() && !this.panel.canSwitch()) return;
    const row = this.rows.roomList().find((item) => rowId(item) === id);
    if (!row || !this.panel.trySwitch()) return;
    this.history.remember();
    this.selection.picked.set(row);
    void this.router.navigate([], {
      queryParams: {
        property: this.propertyId(),
        view: this.view(),
        lease: row.lease?.id,
        room: row.room.id,
      },
    });
  }
}
