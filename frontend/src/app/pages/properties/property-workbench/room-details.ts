import { computed, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { LeasingService } from '../../../api/generated/client';
import type { PropertyFacility, Room } from '../../../api/generated/client/model';
import { formatMoney, missing } from '../../../core/format';
import { errorState, ViewState } from '../../../core/view-state';
import { cycles } from '../../../core/room-rent';
import { WalkthroughRooms } from '../walkthrough-rooms';
import { inactiveFacility } from '../room-labels';

const separator = '、';

/** What the page imports to show the room's rents. */
export const roomDetailImports = [NzTypographyModule];

/** Half months as months: 23 is `11.5`, 12 is `6`. */
function months(halves: number): string {
  return String(halves / 2);
}

/** In the backend's order; inactive ones marked as on the property form. */
function facilityText(facilities: PropertyFacility[]): string {
  const names = facilities.map(({ name, status }) =>
    status === 'inactive' ? name + inactiveFacility : name,
  );
  return names.join(separator) || missing;
}

/** The note's lines, so the page can keep its line breaks; `—` when empty. */
function noteLines(note: string): string[] {
  return note ? note.split(/\r?\n/) : [missing];
}

/**
 * The full record of the room chosen on the workbench, loaded for each new
 * choice. A new choice cancels the load still running and only the record of
 * the room chosen last shows, so no other room's rents ever appear. Call in
 * an injection context.
 */
export function roomDetails(id: () => string | undefined) {
  const walkthrough = inject(WalkthroughRooms, { optional: true });
  const api = inject(LeasingService);
  const detail = rxResource({
    params: () => id(),
    stream: ({ params: room }) => walkthrough?.get(room) ?? api.getRoom(room),
  });
  // A new ID drops the previous record, so it never shows for the next room.
  const room = computed((): Room | null => (detail.hasValue() ? detail.value() : null));
  const state = computed((): ViewState => {
    const error = detail.error();
    return error === undefined ? { kind: 'loading' } : errorState(error);
  });
  return { room, state, cycles, money: formatMoney, months, facilityText, noteLines };
}
