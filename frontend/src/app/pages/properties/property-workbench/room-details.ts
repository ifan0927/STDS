import { computed, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';

import { LeasingService } from '../../../api/generated/client';
import type { Room } from '../../../api/generated/client/model';
import { errorState, ViewState } from '../../../core/view-state';

/**
 * The full record of the room chosen on the workbench, loaded for each new
 * choice. A new choice cancels the load still running and only the record of
 * the room chosen last shows, so no other room's rents ever appear. Call in
 * an injection context.
 */
export function roomDetails(id: () => string | undefined) {
  const api = inject(LeasingService);
  const detail = rxResource({
    params: () => id(),
    stream: ({ params: room }) => api.getRoom(room),
  });
  // A new ID drops the previous record, so it never shows for the next room.
  const room = computed((): Room | null => (detail.hasValue() ? detail.value() : null));
  const state = computed((): ViewState => {
    const error = detail.error();
    return error === undefined ? { kind: 'loading' } : errorState(error);
  });
  function accept(updated: Room) {
    if (updated.id === id()) detail.set(updated);
  }
  function reload(roomId: string) {
    if (roomId === id()) detail.reload();
  }
  return { room, accept, reload, state };
}
