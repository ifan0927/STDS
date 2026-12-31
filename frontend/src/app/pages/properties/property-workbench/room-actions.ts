import { HttpErrorResponse } from '@angular/common/http';
import { computed, effect, inject, linkedSignal, signal } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { finalize, tap, type Observable } from 'rxjs';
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

// Apply accepted changes in place when the list has data and no request in flight.
// Restart an initial load if a change arrives before any rows are available.
export function roomListResource<T>(
  query: () => T | undefined,
  load: (params: T) => Observable<WorkbenchRow[]>,
) {
  const revision = signal(0);
  const list = rxResource({
    params: () => {
      const criteria = query();
      return criteria === undefined ? undefined : { criteria, revision: revision() };
    },
    stream: ({ params }) => load(params.criteria),
  });
  // A new query supersedes any queued reload of the previous list.
  const pending = linkedSignal({ source: query, computation: () => false });
  effect(() => {
    if (!pending() || list.isLoading()) return;
    pending.set(false);
    list.reload();
  });

  function refresh() {
    // Keep the selected row and its payment draft while the same list reloads.
    if (list.hasValue() && list.isLoading()) {
      pending.set(true);
      return;
    }
    if (!list.reload() && !list.hasValue()) revision.update((value) => value + 1);
  }
  function accept(updated: RoomListItem) {
    // During a background reload, defer the change to the queued reload.
    if (list.isLoading()) refresh();
    else if (list.hasValue()) {
      list.set(
        list
          .value()
          .map((item) => (item.room.id === updated.id ? { ...item, room: updated } : item)),
      );
    }
  }
  return { list, accept, refresh };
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
