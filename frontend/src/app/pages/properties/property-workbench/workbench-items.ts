import type { PropertyListItem, RoomListItem } from '../../../api/generated/client/model';
import type { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { roomStatuses } from '../room-labels';

export function propertyOption({ id, displayName, status }: PropertyListItem) {
  return { value: id, label: status === 'ended' ? `${displayName}（已結束代管）` : displayName };
}

export function roomItem(room: RoomListItem, grouped: boolean): SelectableItem {
  const { id, number, status, propertyId, propertyDisplayName } = room;
  return {
    ...{ id, text: number },
    ...(grouped ? { group: { id: propertyId, name: propertyDisplayName } } : {}),
    ...(status === 'inactive'
      ? { status: { text: roomStatuses.inactive.label, color: 'default' as const } }
      : {}),
  };
}

export function roomTitle({ propertyDisplayName, number }: RoomListItem) {
  return `${propertyDisplayName} ${number}`;
}
