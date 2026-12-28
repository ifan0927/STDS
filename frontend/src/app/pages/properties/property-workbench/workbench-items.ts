import type { PropertyListItem, RoomListItem } from '../../../api/generated/client/model';
import type { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { roomStatuses } from '../room-labels';

export function propertyOption({ id, displayName, status }: PropertyListItem) {
  return { value: id, label: status === 'ended' ? `${displayName}（已結束代管）` : displayName };
}

export type View = 'all' | 'expiring' | 'vacant';
export interface WorkbenchRow {
  room: Pick<RoomListItem, 'id' | 'number' | 'propertyId' | 'propertyDisplayName' | 'status'>;
  lease?: {
    id: string;
    tenantName: string;
    startDate: string;
    endDate: string;
    status: 'upcoming' | 'active' | 'expired';
    daysToEnd: number;
    hasNext: boolean;
  };
  allowedActions: string[];
}

export function rowStatus({ room, lease }: WorkbenchRow): SelectableItem['status'] {
  if (room.status === 'inactive') return { text: roomStatuses.inactive.label, color: 'default' };
  if (!lease) return;
  const { status, daysToEnd: days } = lease;
  if (status === 'upcoming') return { text: `${lease.startDate} 起租`, color: 'default' };
  if (status === 'expired')
    return {
      text: `已到期 ${-days} 天`,
      color: days < -30 ? 'error' : 'warning',
    };
  if (days === 0) return { text: '今日到期', color: 'warning' };
  if (days <= 60) return { text: `剩餘 ${days} 天`, color: 'default' };
  return undefined;
}

const recent = { id: 'recent', name: '已到期或 60 天內到期' };
const overdue = { id: 'overdue', name: '到期超過 90 天，尚未處理' };

export function roomItem(row: WorkbenchRow, view: View, allProperties: boolean): SelectableItem {
  const { room, lease } = row;
  const grouped = view !== 'expiring' && allProperties;
  const secondary = [
    allProperties && view === 'expiring' ? room.propertyDisplayName : '',
    lease?.hasNext ? '已簽新約' : '',
  ]
    .filter(Boolean)
    .join(' ');
  const item: SelectableItem = {
    id: room.id,
    text: `${room.number} ${lease?.tenantName ?? '空房'}`,
  };
  if (secondary) item.secondary = secondary;
  const status = rowStatus(row);
  if (status) item.status = status;
  if (grouped) item.group = { id: room.propertyId, name: room.propertyDisplayName };
  if (view === 'expiring' && lease) item.group = lease.daysToEnd < -90 ? overdue : recent;
  return item;
}

export function roomTitle({ propertyDisplayName, number }: WorkbenchRow['room']) {
  return `${propertyDisplayName} ${number}`;
}
