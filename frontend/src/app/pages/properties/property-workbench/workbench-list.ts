import { Directive, computed, inject, input, linkedSignal, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { LeasingService } from '../../../api/generated/client';
import type { RoomListItem } from '../../../api/generated/client/model';
import {
  listPropertiesQueryPageSizeMax,
  listRoomsQueryPageSizeMax,
  listRoomsQueryQMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { propertyOption, roomItem } from './workbench-items';
import { roomListResource } from './room-actions';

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
    this.loadRooms(propertyId, ''),
  );
  // A new scope or search text cancels the search still loading.
  readonly searchRooms = roomListResource(
    () => {
      const [propertyId, q] = [this.scope(), this.q()];
      return propertyId === undefined || !q ? undefined : { propertyId, q };
    },
    ({ propertyId, q }) => this.loadRooms(propertyId, q),
  );
  private readonly shown = computed(() => (this.q() ? this.searchRooms : this.scopeRooms).list);
  private readonly roomList = computed(() => {
    const rooms = this.shown();
    return rooms.hasValue() ? rooms.value() : [];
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
      items: this.roomList().map((room) => roomItem(room, this.allShown())),
      emptyText: this.q() ? noMatch : noRooms,
    };
  });

  // The room last picked from the list, kept until the scope changes, so it
  // shows even when the whole scope failed to load.
  private readonly picked = linkedSignal<string | undefined, RoomListItem | null>({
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
    const rooms = this.scopeRooms.list.hasValue() ? this.scopeRooms.list.value() : [];
    const picked = this.picked();
    const candidates = picked ? [...rooms, picked] : rooms;
    const id = listedId(
      this.room(),
      candidates.map(({ id }) => id),
    );
    return candidates.find((room) => room.id === id) ?? null;
  });

  selectProperty(property: string): void {
    void this.router.navigate([], { queryParams: { property: property || null } });
  }

  private loadRooms(propertyId: string, q: string) {
    return loadAllPages((page) =>
      this.api.listRooms({
        ...(propertyId ? { propertyId } : {}),
        ...(q ? { q } : {}),
        page,
        pageSize: listRoomsQueryPageSizeMax,
      }),
    );
  }

  selectRoom(room: string): void {
    this.picked.set(this.roomList().find(({ id }) => id === room) ?? null);
    void this.router.navigate([], { queryParams: { property: this.propertyId(), room } });
  }
}
