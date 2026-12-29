import type { ListWorkbenchRowsView as View } from '../../../api/generated/client/model';
import { Directive, computed, inject, input, effect, signal, viewChild } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { LeasingService } from '../../../api/generated/client';
import { workbenchSelection } from './workbench-selection';
import { workbenchSearch } from './workbench-search';
import {
  listPropertiesQueryPageSizeMax,
  listWorkbenchRowsQueryQMax,
  listWorkbenchRowsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { UrlValue } from '../../../core/list-query';
import { common } from '../../../core/shared-text';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import { SelectableList, SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { propertyOption, roomItem, rowId } from './workbench-items';
import { roomListResource } from './room-actions';

const views = [
  { value: 'expiring', label: '快到期', empty: '沒有符合條件的房間或房客' },
  { value: 'vacant', label: '空房', empty: '沒有空房' },
  { value: 'all', label: common.all, empty: '尚無房間' },
] satisfies { value: View; label: string; empty: string }[];
const loadingProperties = '正在讀取物業';
const loadingRooms = '正在讀取房間';
const allProperties = { value: '', label: '全部物業' };
const propertyNotFound = '找不到此物業';
const noRooms = '尚無房間';
const noMatch = '沒有符合條件的房間或房客';

// UUIDs ignore case (the contract accepts both); only the list's own ID is used.
function listedId(value: UrlValue, ids: string[]): string | null {
  const text = typeof value === 'string' ? value.toLowerCase() : undefined;
  return ids.find((id) => id.toLowerCase() === text) ?? null;
}

interface LeftState {
  items: SelectableItem[];
  loading?: string;
  error?: string;
  emptyText: string;
}

@Directive()
export abstract class WorkbenchList {
  readonly property = input<UrlValue>();
  readonly view = input<UrlValue>();
  readonly views = views;
  readonly current = computed(
    () => views.find((option) => option.value === this.view()) ?? views[2],
  );
  readonly lease = input<UrlValue>();
  readonly room = input<UrlValue>();
  readonly tab = input<UrlValue>();

  readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);

  readonly properties = rxResource({
    params: () => (this.forbidden ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        this.api.listProperties({ page, pageSize: listPropertiesQueryPageSizeMax }),
      ),
  });
  readonly options = computed(() => [
    allProperties,
    ...(this.properties.hasValue() ? this.properties.value().map(propertyOption) : []),
  ]);
  readonly propertyId = computed(() =>
    listedId(
      this.property(),
      this.properties.hasValue() ? this.properties.value().map(({ id }) => id) : [],
    ),
  );
  readonly allShown = computed(() => this.property() === undefined);
  private readonly list = viewChild(SelectableList);
  private readonly pending = signal<'search' | 'navigation' | null>(null);
  private readonly history = workbenchSearch(this.list, () => this.pending.set(null));
  readonly search = this.history.search;
  private readonly q = computed(() =>
    Array.from(this.search()).slice(0, listWorkbenchRowsQueryQMax).join(''),
  );
  // '' for every property, an ID for one, undefined when there is nothing to list.
  private readonly scope = computed(() => {
    if (this.forbidden) return undefined;
    return this.allShown() ? '' : (this.propertyId() ?? undefined);
  });
  // Every room in scope, apart from the search, so a search never cancels it:
  // it decides whether the room in the address exists.
  readonly scopeRooms = roomListResource(this.scope, (propertyId) =>
    this.loadRows(propertyId, 'all'),
  );
  readonly filteredRooms = roomListResource(
    () => {
      const propertyId = this.scope();
      const view = this.current().value;
      return propertyId === undefined || view === 'all' ? undefined : { propertyId, view };
    },
    ({ propertyId, view }) => this.loadRows(propertyId, view),
  );
  readonly searchRooms = roomListResource(
    () => (this.forbidden || !this.q() ? undefined : this.q()),
    (q) => this.loadRows('', 'all', q),
  );
  private readonly shown = computed(() => {
    if (this.q()) return this.searchRooms.list;
    return (this.current().value === 'all' ? this.scopeRooms : this.filteredRooms).list;
  });
  private readonly roomList = computed(() => {
    const rooms = this.shown();
    const rows = rooms.hasValue() ? rooms.value() : [];
    const property = this.propertyId();
    if (!this.q() || !property) return rows;
    return [
      ...rows.filter((r) => r.room.propertyId === property),
      ...rows.filter((r) => r.room.propertyId !== property),
    ];
  });

  readonly left = computed<LeftState>(() => {
    const none = { items: [], emptyText: noRooms };
    if (this.properties.error())
      return { ...none, error: readProblem(this.properties.error()).message };
    if (!this.allShown()) {
      if (this.properties.isLoading()) return { ...none, loading: loadingProperties };
      if (this.propertyId() === null) return { ...none, emptyText: propertyNotFound };
    }
    const rooms = this.shown();
    if (rooms.isLoading()) return { ...none, loading: loadingRooms };
    if (rooms.error()) return { ...none, error: readProblem(rooms.error()).message };
    return {
      items: this.roomList().map((room) =>
        roomItem(room, this.q() ? 'search' : this.current().value, this.allShown()),
      ),
      emptyText: this.q() ? noMatch : this.current().empty,
    };
  });

  private readonly selection = workbenchSelection(
    this.room,
    this.lease,
    () => (this.scopeRooms.list.hasValue() ? this.scopeRooms.list.value() : undefined),
    this.roomList,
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

  constructor() {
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
    this.beginChange();
    if (this.tab()) this.selectTab(null);
    this.search.set(text);
    this.pending.set('search');
  }

  selectView(view: View): void {
    if (!this.search() && view === this.current().value) return;
    this.beginChange();
    this.history.restore('');
    this.navigate({ view });
  }

  selectProperty(property: string): void {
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

  private loadRows(propertyId: string, view: View, q?: string) {
    return loadAllPages((page) =>
      this.api.listWorkbenchRows({
        q,
        ...(propertyId ? { propertyId } : {}),
        ...(view === 'all' ? {} : { view }),
        page,
        pageSize: listWorkbenchRowsQueryPageSizeMax,
      }),
    );
  }

  selectRoom(id: string): void {
    const row = this.roomList().find((item) => rowId(item) === id);
    if (!row) return;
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
