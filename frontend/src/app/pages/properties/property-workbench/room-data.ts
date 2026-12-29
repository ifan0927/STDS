import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import type { PropertyFacility, Room } from '../../../api/generated/client/model';
import { formatArea, formatMoney, missing } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { inactiveFacility, roomStatuses, roomTypes } from '../room-labels';

const separator = '、';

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

@Component({
  selector: 'app-room-data',
  imports: [NzDescriptionsModule, NzFlexModule, NzTagModule, NzTypographyModule],
  templateUrl: './room-data.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomData {
  readonly room = input.required<Room>();

  protected readonly roomTypes = roomTypes;
  protected readonly roomStatuses = roomStatuses;
  protected readonly formatArea = formatArea;
  protected readonly missing = missing;
  protected readonly facilityText = facilityText;
  protected readonly noteLines = noteLines;
  protected readonly cycles = cycles;
  protected readonly money = formatMoney;
  protected readonly months = months;
}
