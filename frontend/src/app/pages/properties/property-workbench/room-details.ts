import { computed, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { NzTableModule } from 'ng-zorro-antd/table';

import type { PropertyFacility } from '../../../api/generated/client/model';
import { formatMoney, missing } from '../../../core/format';
import { errorState, ViewState } from '../../../core/view-state';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';
import { RentCycle, RoomDetail, RoomWalkthrough } from './rooms.walkthrough';

const cycles: Record<RentCycle, string> = {
  annual: '年繳',
  semiannual: '半年繳',
  quarterly: '季繳',
  monthly: '月繳',
};
const inactiveFacility = '（已停用）';
const separator = '、';

/** What the page imports to show the room's rents. */
export const roomDetailImports = [NzTableModule, ListColumn, ListColumns, ListTable, PanelTable];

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
  const api = inject(RoomWalkthrough);
  const detail = rxResource({
    params: () => id(),
    stream: ({ params: room }) => api.getRoom(room),
  });
  // A new ID drops the previous record, so it never shows for the next room.
  const room = computed((): RoomDetail | null => (detail.hasValue() ? detail.value() : null));
  const state = computed((): ViewState => {
    const error = detail.error();
    return error === undefined ? { kind: 'loading' } : errorState(error);
  });
  return { room, state, cycles, money: formatMoney, months, facilityText, noteLines };
}
