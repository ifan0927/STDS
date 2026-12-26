import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  linkedSignal,
  signal,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { CurrentUser } from '../../../core/current-user';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { NzModalModule } from 'ng-zorro-antd/modal';
import { ActionButton } from '../../../templates/action-button/action-button';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { RoomWalkthrough } from '../room-walkthrough';
import { LeasingService } from '../../../api/generated/client';
import type { RoomListItem } from '../../../api/generated/client/model';
import {
  listPropertiesQueryPageSizeMax,
  listRoomsQueryPageSizeMax,
  listRoomsQueryQMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { formatArea, missing } from '../../../core/format';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import { common, pageNames } from '../../../core/shared-text';
import { ViewState } from '../../../core/view-state';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { PanelActions } from '../../../templates/panel/panel-actions';
import { Panel } from '../../../templates/panel/panel';
import { SelectableItem, SelectableList } from '../../../templates/selectable-list/selectable-list';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { roomStatuses, roomTypes } from '../room-labels';
import { propertyOption, roomItem, roomTitle } from './workbench-items';
import { map } from 'rxjs';
import { roomAction } from './room-actions';
import { roomDetailImports, roomDetails } from './room-details';

const loadingProperties = '正在讀取物業';
const loadingRooms = '正在讀取房間';
const allProperties = { value: '', label: '全部物業' };
const propertyNotFound = '找不到此物業';
const noRooms = '尚無房間';
const noMatch = '沒有符合條件的房間';
const noRoom: ViewState = { kind: 'empty', title: '請從左側選擇房間' };
const roomNotFound: ViewState = { kind: 'notFound', title: '找不到此房間' };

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
@Component({
  selector: 'app-property-workbench-page',
  providers: [ConfirmDialog],
  imports: [
    ActionButton,
    NzModalModule,
    RouterLink,
    NzButtonModule,
    NzIconModule,
    FormsModule,
    NzDescriptionsModule,
    NzSelectModule,
    NzTagModule,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    Panel,
    PanelActions,
    SelectableList,
    ViewStateDisplay,
    roomDetailImports,
  ],
  templateUrl: './property-workbench-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyWorkbenchPage {
  readonly property = input<UrlValue>();
  readonly room = input<UrlValue>();

  protected readonly common = common;
  protected readonly pageNames = pageNames;
  protected readonly roomTypes = roomTypes;
  protected readonly roomStatuses = roomStatuses;
  protected readonly roomTitle = roomTitle;
  protected readonly formatArea = formatArea;
  protected readonly missing = missing;
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  protected readonly user = inject(CurrentUser);
  private readonly walkthrough = inject(RoomWalkthrough);
  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);

  protected readonly properties = rxResource({
    params: () => (this.forbidden ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        this.api.listProperties({ page, pageSize: listPropertiesQueryPageSizeMax }),
      ).pipe(map((items) => this.walkthrough.properties(items))),
  });
  protected readonly creation = computed(() => {
    const action = 'leasing.room.create';
    if (this.allShown()) return { allowed: this.user.can(action) };
    const property = this.properties.hasValue()
      ? this.properties.value().find((item) => item.id === this.propertyId())
      : undefined;
    return {
      allowed: property?.allowedActions?.includes(action),
      reason: property?.blockedActions?.find((item) => item.action === action)?.reason,
    };
  });
  protected readonly options = computed(() => [
    allProperties,
    ...(this.properties.hasValue() ? this.properties.value().map(propertyOption) : []),
  ]);
  protected readonly propertyId = computed(() =>
    listedId(
      this.property(),
      this.properties.hasValue() ? this.properties.value().map(({ id }) => id) : [],
    ),
  );
  protected readonly allShown = computed(() => this.property() === undefined);
  /** The trimmed search text; it stays when the property changes. */
  protected readonly search = signal('');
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
  private readonly scopeRooms = rxResource({
    params: () => this.scope(),
    stream: ({ params: propertyId }) => this.loadRooms(propertyId, ''),
  });
  // A new scope or search text cancels the search still loading.
  private readonly searchRooms = rxResource({
    params: () => {
      const [propertyId, q] = [this.scope(), this.q()];
      return propertyId === undefined || !q ? undefined : { propertyId, q };
    },
    stream: ({ params: { propertyId, q } }) => this.loadRooms(propertyId, q),
  });
  private readonly shown = computed(() => (this.q() ? this.searchRooms : this.scopeRooms));
  private readonly roomList = computed(() => {
    const rooms = this.shown();
    return rooms.hasValue() ? rooms.value() : [];
  });

  protected readonly left = computed<LeftState>(() => {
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

  protected readonly selected = computed(() => {
    const rooms = this.scopeRooms.hasValue() ? this.scopeRooms.value() : [];
    const picked = this.picked();
    const candidates = picked ? [...rooms, picked] : rooms;
    const id = listedId(
      this.room(),
      candidates.map(({ id }) => id),
    );
    return candidates.find((room) => room.id === id) ?? null;
  });
  protected readonly details = roomDetails(() => this.selected()?.id);

  protected readonly change = roomAction(this.details.room);
  protected readonly right = computed<ViewState>(() => {
    if (this.room() === undefined) return noRoom;
    if (this.selected()) return { kind: 'ready' };
    if (this.properties.isLoading() || this.scopeRooms.isLoading()) return { kind: 'loading' };
    if (this.properties.error() || this.scopeRooms.error()) return noRoom;
    return roomNotFound;
  });

  protected selectProperty(property: string): void {
    void this.router.navigate([], { queryParams: { property: property || null } });
  }

  private loadRooms(propertyId: string, q: string) {
    return this.walkthrough.list(propertyId, q, () =>
      loadAllPages((page) =>
        this.api.listRooms({
          ...(propertyId ? { propertyId } : {}),
          ...(q ? { q } : {}),
          page,
          pageSize: listRoomsQueryPageSizeMax,
        }),
      ),
    );
  }

  protected selectRoom(room: string): void {
    this.picked.set(this.roomList().find(({ id }) => id === room) ?? null);
    void this.router.navigate([], { queryParams: { property: this.propertyId(), room } });
  }
}
