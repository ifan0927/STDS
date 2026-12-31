import { HttpErrorResponse } from '@angular/common/http';
import { computed, DestroyRef, inject, signal } from '@angular/core';
import { rxResource, takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { filter, finalize, firstValueFrom, takeUntil, tap, type Observable } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { RoomListItem, WorkbenchRow } from '../../../api/generated/client/model';
import { common } from '../../../core/shared-text';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import type { roomDetails } from './room-details';
import { roomTitle } from './workbench-items';

const deactivate = {
  action: 'leasing.room.deactivate',
  verb: common.deactivate,
  consequence: '停用後不能再建立新租約，資料會保留，之後可以恢復。',
} as const;

const changes = [
  deactivate,
  {
    action: 'leasing.room.restore',
    verb: common.restore,
    consequence: '恢復後可以再出租。',
  },
] as const;

// A failed or cancelled read returns null. Inactive queries have nothing to apply.
export type RefreshUpdate = { apply?: () => void } | null;

// Apply accepted changes in place when the list has data and no request in flight.
// Restart an initial load if a change arrives before any rows are available.
export function roomListResource<T>(
  query: () => T | undefined,
  load: (params: T) => Observable<WorkbenchRow[]>,
) {
  const revision = signal(0);
  const criteria = computed(query);
  const destroy = inject(DestroyRef);
  const changes = toObservable(criteria);
  const list = rxResource({
    params: () => {
      const value = criteria();
      return value === undefined ? undefined : { criteria: value, revision: revision() };
    },
    stream: ({ params }) => load(params.criteria),
  });

  // Serialize reads for the same query. A different query cancels those reads
  // and uses the resource's normal loading and error states.
  let active: Promise<WorkbenchRow[] | null> | undefined;
  let version = 0;
  async function prepare(): Promise<RefreshUpdate> {
    const params = criteria();
    if (params === undefined) return {};
    const current = ++version;
    if (active) await active;
    if (destroy.destroyed || criteria() !== params || current !== version) return null;
    const request = firstValueFrom(
      load(params).pipe(
        takeUntil(changes.pipe(filter(() => criteria() !== params))),
        takeUntilDestroyed(destroy),
      ),
    ).catch(() => null);
    active = request;
    const rows = await request;
    if (active === request) active = undefined;
    if (!rows || current !== version || criteria() !== params) return null;
    return { apply: () => list.set(rows) };
  }

  async function refresh() {
    if (!list.hasValue()) {
      if (!list.reload()) revision.update((value) => value + 1);
      return;
    }
    const update = await prepare();
    update?.apply?.();
  }

  function accept(updated: RoomListItem) {
    // During a background reload, defer the change to the queued reload.
    if (active || list.isLoading()) void refresh();
    else if (list.hasValue()) {
      version++;
      list.set(
        list
          .value()
          .map((item) => (item.room.id === updated.id ? { ...item, room: updated } : item)),
      );
    }
  }
  return { list, accept, refresh, prepare };
}

export function roomAction(
  details: ReturnType<typeof roomDetails>,
  changed: (room: RoomListItem) => void,
  leased: () => void,
) {
  const busy = signal(false);
  const dialog = inject(ConfirmDialog);
  const api = inject(LeasingService);
  return computed(() => {
    const room = details.room();
    if (!room) return null;
    const reason = room.blockedActions.find(({ action }) => action === deactivate.action)?.reason;
    const change = reason
      ? deactivate
      : changes.find(({ action }) => room.allowedActions.includes(action));
    if (!change) return null;
    const { verb, consequence, action } = change;
    const name = roomTitle(room);
    return {
      verb,
      reason,
      busy,
      confirm: () => {
        if (busy() || reason) return;
        dialog.open({
          question: `確定要${verb} ${name} 嗎？`,
          consequence,
          verb,
          destructive: false,
          request: () => {
            busy.set(true);
            const request =
              action === deactivate.action ? api.deactivateRoom(room.id) : api.restoreRoom(room.id);
            return request.pipe(
              tap({
                next: (updated) => {
                  details.accept(updated);
                  changed(updated);
                },
                error: (error: unknown) => {
                  if (
                    action === deactivate.action &&
                    error instanceof HttpErrorResponse &&
                    error.status === 409 &&
                    error.error?.code === 'leasing.room_leased'
                  ) {
                    details.reload(room.id);
                    leased();
                  }
                },
              }),
              finalize(() => busy.set(false)),
            );
          },
          success: `已${verb} ${name}`,
          done: () => undefined,
        });
      },
    };
  });
}
