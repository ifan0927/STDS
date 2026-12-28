import type {
  WorkbenchRow,
  ListWorkbenchRowsView as View,
} from '../../../api/generated/client/model';
import { Directive, computed, inject, input, linkedSignal, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { LeasingService } from '../../../api/generated/client';
import { map } from 'rxjs';
import {
  listPropertiesQueryPageSizeMax,
  listRoomsQueryPageSizeMax,
  listRoomsQueryQMax,
  listWorkbenchRowsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { UrlValue } from '../../../core/list-query';
import { common } from '../../../core/shared-text';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { propertyOption, roomItem } from './workbench-items';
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
const noMatch = '沒有符合條件的房間';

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

/**
 * The rooms of every property (grouped by property) or of one property on the
 * left, the chosen room on the right. The address holds both choices
 * (`?property=…&room=…`, no property for every property); each choice is a new
 * history entry. The room number search stays out of the address and is done
 * by the backend. Only IDs from the loaded lists are used, so an address never
 * sends a bad ID.
 */
@Directive()
export abstract class WorkbenchList {
  readonly property = input<UrlValue>();
  readonly view = input<UrlValue>();
  readonly views = views;
  readonly current = computed(
    () => views.find((option) => option.value === this.view()) ?? views[2],
  );
  readonly room = input<UrlValue>();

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
  /** The trimmed search text; it stays when the property changes. */
  readonly search = signal('');
  // Longer text cannot match a room number; cut it to what the contract accepts.
  private readonly q = computed(() =>
    Array.from(this.search()).slice(0, listRoomsQueryQMax).join(''),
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
    () => {
      const [propertyId, q] = [this.scope(), this.q()];
      return propertyId === undefined || !q ? undefined : { propertyId, q };
    },
    ({ propertyId, q }) =>
      loadAllPages((page) =>
        this.api.listRooms({
          ...(propertyId ? { propertyId } : {}),
          q,
          page,
          pageSize: listRoomsQueryPageSizeMax,
        }),
      ).pipe(map((rooms) => rooms.map((room): WorkbenchRow => ({ room, allowedActions: [] })))),
  );
  private readonly shown = computed(
    () => (this.current().value === 'all' ? this.scopeRooms : this.filteredRooms).list,
  );
  private readonly roomList = computed(() => {
    const rooms = this.shown();
    const rows = rooms.hasValue() ? rooms.value() : [];
    const search = this.searchRooms.list;
    if (!this.q() || !search.hasValue()) return rows;
    // A number search can finish before the unfiltered room list.
    if (this.current().value === 'all') {
      const indexed = new Map(rows.map((row) => [row.room.id, row]));
      return search
        .value()
        .map((found) => indexed.get(found.room.id) ?? { ...found, searchOnly: true });
    }
    const matches = new Set(search.value().map(({ room }) => room.id));
    return rows.filter(({ room }) => matches.has(room.id));
  });

  readonly left = computed<LeftState>(() => {
    const none = { items: [], emptyText: noRooms };
    if (this.properties.error())
      return { ...none, error: readProblem(this.properties.error()).message };
    if (!this.allShown()) {
      if (this.properties.isLoading()) return { ...none, loading: loadingProperties };
      if (this.propertyId() === null) return { ...none, emptyText: propertyNotFound };
    }
    const rooms = this.q() && this.current().value === 'all' ? this.searchRooms.list : this.shown();
    if (this.q()) {
      const search = this.searchRooms.list;
      if (search.isLoading()) return { ...none, loading: loadingRooms };
      if (search.error()) return { ...none, error: readProblem(search.error()).message };
    }
    if (rooms.isLoading()) return { ...none, loading: loadingRooms };
    if (rooms.error()) return { ...none, error: readProblem(rooms.error()).message };
    return {
      items: this.roomList().map((room) => roomItem(room, this.current().value, this.allShown())),
      emptyText: this.q() ? noMatch : this.current().empty,
    };
  });

  // The room last picked from the list, kept until the scope changes, so it
  // shows even when the whole scope failed to load.
  private readonly picked = linkedSignal<string | undefined, WorkbenchRow['room'] | null>({
    source: this.scope,
    computation: () => null,
  });

  protected readonly listLoading = computed(
    () => this.properties.isLoading() || this.scopeRooms.list.isLoading(),
  );
  protected readonly listFailed = computed(() =>
    Boolean(this.properties.error() || this.scopeRooms.list.error()),
  );

  readonly selected = computed(() => {
    const rooms = this.scopeRooms.list.hasValue()
      ? this.scopeRooms.list.value().map((row) => row.room)
      : [];
    const picked = this.picked();
    const candidates = picked ? [...rooms, picked] : rooms;
    const id = listedId(
      this.room(),
      candidates.map(({ id }) => id),
    );
    return candidates.find((room) => room.id === id) ?? null;
  });

  selectView(view: View): void {
    void this.router.navigate([], { queryParamsHandling: 'merge', queryParams: { view } });
  }

  selectProperty(property: string): void {
    void this.router.navigate([], {
      queryParams: { property: property || null, view: this.view() },
    });
  }

  private loadRows(propertyId: string, view: View) {
    return loadAllPages((page) =>
      this.api.listWorkbenchRows({
        ...(propertyId ? { propertyId } : {}),
        ...(view === 'all' ? {} : { view }),
        page,
        pageSize: listWorkbenchRowsQueryPageSizeMax,
      }),
    );
  }

  selectRoom(room: string): void {
    this.picked.set(this.roomList().find((row) => row.room.id === room)?.room ?? null);
    void this.router.navigate([], {
      queryParams: { property: this.propertyId(), room, view: this.view() },
    });
  }
}
