import { Walkthrough, pendingItem } from './walkthrough';
import type { ListWorkbenchRowsView as View } from '../../../api/generated/client/model';
import { computed, inject } from '@angular/core';
import { LeasingService } from '../../../api/generated/client';
import {
  listWorkbenchRowsQueryQMax,
  listWorkbenchRowsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { UrlValue } from '../../../core/list-query';
import { common } from '../../../core/shared-text';
import { loadAllPages } from '../../../core/load-all-pages';
import { readProblem } from '../../../core/problem';
import type { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { roomItem } from './workbench-items';
import type { workbenchScope } from './workbench-scope';
import { roomListResource } from './room-actions';

const regular = [
  { value: 'expiring', label: '快到期', empty: '沒有符合條件的房間或房客' },
  { value: 'vacant', label: '空房', empty: '沒有空房' },
  { value: 'all', label: common.all, empty: '尚無房間' },
] satisfies { value: View; label: string; empty: string }[];
const loadingProperties = '正在讀取物業';
const loadingRooms = '正在讀取房間';
const propertyNotFound = '找不到此物業';
const noRooms = '尚無房間';
const noMatch = '沒有符合條件的房間或房客';

interface LeftState {
  items: SelectableItem[];
  loading?: string;
  error?: string;
  emptyText: string;
}

export function workbenchRows(
  { forbidden, properties, propertyId, allShown, scope }: ReturnType<typeof workbenchScope>,
  view: () => UrlValue,
  search: () => string,
) {
  const api = inject(LeasingService);
  const demo = inject(Walkthrough, { optional: true });
  const pending = { value: 'pending', label: '待收', empty: '沒有待收款項' } as const;
  const views = demo ? [pending, ...regular] : regular;
  const current = computed(
    () =>
      views.find((option) => option.value === view()) ?? (demo && !view() ? pending : regular[2]),
  );
  const queue = computed(() =>
    demo && !q() && current().value === 'pending'
      ? demo.pending().filter((e) => !propertyId() || e.row.room.propertyId === propertyId())
      : null,
  );
  const q = computed(() => Array.from(search()).slice(0, listWorkbenchRowsQueryQMax).join(''));

  function loadRows(propertyId: string, view: View, q?: string) {
    return loadAllPages((page) =>
      api.listWorkbenchRows({
        q,
        ...(propertyId ? { propertyId } : {}),
        ...(view === 'all' ? {} : { view }),
        page,
        pageSize: listWorkbenchRowsQueryPageSizeMax,
      }),
    );
  }

  // Every room in scope, apart from the search, so a search never cancels it:
  // it decides whether the room in the address exists.
  const scopeRooms = roomListResource(scope, (propertyId) => loadRows(propertyId, 'all'));
  const filteredRooms = roomListResource(
    () => {
      const propertyId = scope();
      const view = current().value;
      return propertyId === undefined || view === 'pending' || view === 'all'
        ? undefined
        : { propertyId, view };
    },
    ({ propertyId, view }) => loadRows(propertyId, view),
  );
  const searchRooms = roomListResource(
    () => (forbidden || !q() ? undefined : q()),
    (q) => loadRows('', 'all', q),
  );
  const shown = computed(() => {
    if (q()) return searchRooms.list;
    return (current().value === 'all' ? scopeRooms : filteredRooms).list;
  });
  const roomList = computed(() => {
    if (queue()) return queue()!.map((e) => e.row);
    const rooms = shown();
    const rows = rooms.hasValue() ? rooms.value() : [];
    const property = propertyId();
    if (!q() || !property) return rows;
    return [
      ...rows.filter((r) => r.room.propertyId === property),
      ...rows.filter((r) => r.room.propertyId !== property),
    ];
  });

  const left = computed<LeftState>(() => {
    const none = { items: [], emptyText: noRooms };
    if (properties.error()) return { ...none, error: readProblem(properties.error()).message };
    if (!allShown()) {
      if (properties.isLoading()) return { ...none, loading: loadingProperties };
      if (propertyId() === null) return { ...none, emptyText: propertyNotFound };
    }
    if (queue()) return { items: queue()!.map(pendingItem), emptyText: pending.empty };
    const rooms = shown();
    if (rooms.isLoading()) return { ...none, loading: loadingRooms };
    if (rooms.error()) return { ...none, error: readProblem(rooms.error()).message };
    return {
      items: roomList().map((room) =>
        roomItem(room, q() ? 'search' : (current().value as View), allShown()),
      ),
      emptyText: q() ? noMatch : current().empty,
    };
  });

  return { queue, views, current, scopeRooms, filteredRooms, searchRooms, roomList, left };
}
