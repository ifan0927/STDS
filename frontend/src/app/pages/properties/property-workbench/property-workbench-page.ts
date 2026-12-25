import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { LeasingService } from '../../../api/generated/client';
import type {
  PropertyListItem,
  RoomListItem,
  RoomStatus,
  RoomType,
} from '../../../api/generated/client/model';
import {
  listPropertiesQueryPageSizeMax,
  listRoomsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { formatArea, missing } from '../../../core/format';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import { pageNames } from '../../../core/shared-text';
import { ViewState } from '../../../core/view-state';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';
import { SelectableItem, SelectableList } from '../../../templates/selectable-list/selectable-list';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';

const roomTypes: Record<RoomType, string> = {
  suite: '套房',
  shared: '雅房',
  apartment: '公寓',
  house: '透天',
  parking: '車位',
};
const roomStatuses: Record<RoomStatus, { label: string; color: 'success' | 'default' }> = {
  rentable: { label: '可出租', color: 'success' },
  inactive: { label: '已停用', color: 'default' },
};
const loadingProperties = '正在讀取物業';
const loadingRooms = '正在讀取房間';
const noProperty = '請先選擇物業';
const propertyNotFound = '找不到此物業';
const noRooms = '尚無房間';
const noRoom: ViewState = { kind: 'empty', title: '請從左側選擇房間' };
const roomNotFound: ViewState = { kind: 'notFound', title: '找不到此房間' };

function propertyOption({ id, displayName, status }: PropertyListItem) {
  return { value: id, label: status === 'ended' ? `${displayName}（已結束代管）` : displayName };
}

function roomItem({ id, number, status }: RoomListItem): SelectableItem {
  return status === 'inactive'
    ? { id, text: number, status: { text: roomStatuses.inactive.label, color: 'default' } }
    : { id, text: number };
}

// UUIDs ignore case (the contract accepts both); only the list's own ID is used.
function listedId(value: UrlValue, ids: string[]): string | null {
  const text = typeof value === 'string' ? value.toLowerCase() : undefined;
  return ids.find((id) => id.toLowerCase() === text) ?? null;
}

function roomTitle({ propertyDisplayName, number }: RoomListItem) {
  return `${propertyDisplayName} ${number}`;
}

interface LeftState {
  items: SelectableItem[];
  loading?: string;
  error?: string;
  emptyText: string;
}

/**
 * One property's rooms on the left, the chosen room on the right. The address
 * holds both (`?property=…&room=…`); each choice is a new history entry. Only
 * IDs from the loaded lists are used, so an address never sends a bad ID.
 */
@Component({
  selector: 'app-property-workbench-page',
  imports: [
    FormsModule,
    NzDescriptionsModule,
    NzSelectModule,
    NzTagModule,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    Panel,
    SelectableList,
    ViewStateDisplay,
  ],
  templateUrl: './property-workbench-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyWorkbenchPage {
  readonly property = input<UrlValue>();
  readonly room = input<UrlValue>();

  protected readonly pageNames = pageNames;
  protected readonly roomTypes = roomTypes;
  protected readonly roomStatuses = roomStatuses;
  protected readonly roomTitle = roomTitle;
  protected readonly formatArea = formatArea;
  protected readonly missing = missing;
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  private readonly api = inject(LeasingService);
  private readonly router = inject(Router);

  protected readonly properties = rxResource({
    params: () => (this.forbidden ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        this.api.listProperties({ page, pageSize: listPropertiesQueryPageSizeMax }),
      ),
  });
  protected readonly options = computed(() =>
    this.properties.hasValue() ? this.properties.value().map(propertyOption) : [],
  );
  protected readonly propertyId = computed(() =>
    listedId(
      this.property(),
      this.options().map(({ value }) => value),
    ),
  );
  // A new property cancels the rooms still loading for the previous one.
  private readonly rooms = rxResource({
    params: () => this.propertyId() ?? undefined,
    stream: ({ params: propertyId }) =>
      loadAllPages((page) =>
        this.api.listRooms({ propertyId, page, pageSize: listRoomsQueryPageSizeMax }),
      ),
  });
  private readonly roomList = computed(() => (this.rooms.hasValue() ? this.rooms.value() : []));

  protected readonly left = computed<LeftState>(() => {
    const none = { items: [], emptyText: noProperty };
    if (this.properties.error())
      return { ...none, error: readProblem(this.properties.error()).message };
    if (this.property() === undefined) return none;
    if (this.properties.isLoading()) return { ...none, loading: loadingProperties };
    if (this.propertyId() === null) return { ...none, emptyText: propertyNotFound };
    if (this.rooms.isLoading()) return { ...none, loading: loadingRooms };
    if (this.rooms.error()) return { ...none, error: readProblem(this.rooms.error()).message };
    return { items: this.roomList().map(roomItem), emptyText: noRooms };
  });

  protected readonly selected = computed(() => {
    const id = listedId(
      this.room(),
      this.roomList().map(({ id }) => id),
    );
    return this.roomList().find((room) => room.id === id) ?? null;
  });

  protected readonly right = computed<ViewState>(() => {
    if (this.room() === undefined) return noRoom;
    if (this.properties.isLoading() || this.rooms.isLoading()) return { kind: 'loading' };
    if (this.properties.error() || this.rooms.error()) return noRoom;
    return this.selected() ? { kind: 'ready' } : roomNotFound;
  });

  protected selectProperty(property: string): void {
    void this.router.navigate([], { queryParams: { property } });
  }

  protected selectRoom(room: string): void {
    void this.router.navigate([], { queryParams: { property: this.propertyId(), room } });
  }
}
