import { computed, inject, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { LeasingService } from '../../../api/generated/client';
import type { WorkbenchRow } from '../../../api/generated/client/model';
import {
  ListWorkbenchRowsQueryParams,
  listWorkbenchRowsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { checkedQueryParam, type UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { rowId } from './workbench-items';

export function workbenchSelection(
  room: () => UrlValue,
  lease: () => UrlValue,
  scope: () => WorkbenchRow[] | undefined,
  shown: () => WorkbenchRow[],
) {
  const api = inject(LeasingService);
  const picked = signal<WorkbenchRow | null>(null);
  function match(rows: WorkbenchRow[]) {
    const id = room();
    const contract = lease();
    return rows.find(
      (row) =>
        typeof id === 'string' &&
        row.room.id.toLowerCase() === id.toLowerCase() &&
        (contract === undefined ||
          (typeof contract === 'string' && row.lease?.id.toLowerCase() === contract.toLowerCase())),
    );
  }
  // Unfiltered rows contain only the earliest lease. An address copied from
  // search may name a later lease or a room at a different property.
  const known = computed(() => {
    const previous = picked();
    return match(scope() ?? []) ?? match(shown()) ?? (previous && match([previous]));
  });
  function loadRoom(roomId: string) {
    return loadAllPages((page) =>
      api.listWorkbenchRows({ roomId, page, pageSize: listWorkbenchRowsQueryPageSizeMax }),
    );
  }
  const other = rxResource({
    params: () => {
      if (known() || !scope()) return undefined;
      return checkedQueryParam(room(), ListWorkbenchRowsQueryParams.shape.roomId);
    },
    stream: ({ params }) => loadRoom(params),
  });
  const selected = computed(
    () => known() ?? (other.hasValue() ? (match(other.value()) ?? null) : null),
  );
  const selectedId = computed(() => {
    const row = selected();
    return row ? rowId(row) : null;
  });
  return { picked, selected, selectedId, other, loadRoom };
}
