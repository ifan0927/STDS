import type {
  PropertyListItem,
  WorkbenchLease,
  WorkbenchRow,
  ListWorkbenchRowsView as View,
} from '../../../api/generated/client/model';
import type { SelectableItem } from '../../../templates/selectable-list/selectable-list';
import { formatMoney } from '../../../core/format';
import { roomStatuses } from '../room-labels';

export function propertyOption({ id, displayName, status }: PropertyListItem) {
  return { value: id, label: status === 'ended' ? `${displayName}（已結束代管）` : displayName };
}

export function rowStatus({ room, lease }: WorkbenchRow): SelectableItem['status'] {
  if (room.status === 'inactive') return { text: roomStatuses.inactive.label, color: 'default' };
  return lease && leaseStatus(lease);
}

export function leaseStatus(
  lease: Pick<WorkbenchLease, 'status' | 'daysToEnd' | 'startDate'>,
): SelectableItem['status'] {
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

export function rowId({ room, lease }: WorkbenchRow) {
  return lease ? room.id + '/' + lease.id : room.id;
}

export function roomItem(
  row: WorkbenchRow,
  view: View | 'search',
  allProperties: boolean,
): SelectableItem {
  const { room, lease } = row;
  if (view === 'due' && row.due && lease) {
    const { overdueDays: days, rentOutstanding, depositOutstanding } = row.due;
    return {
      id: rowId(row),
      text: `${room.number} ${lease.tenantName}`,
      secondary: [
        room.propertyDisplayName,
        rentOutstanding ? `租金 ${formatMoney(rentOutstanding)}` : '',
        depositOutstanding ? `押金 ${formatMoney(depositOutstanding)}` : '',
      ]
        .filter(Boolean)
        .join(' '),
      status: {
        text: days ? `逾期 ${days} 天` : '今日到期',
        color: days > 30 ? 'error' : 'warning',
      },
      group:
        days > 30
          ? { id: 'late', name: '逾期超過 30 天' }
          : days > 7
            ? { id: 'middle', name: '逾期 8 至 30 天' }
            : { id: 'week', name: '今日到期或逾期 7 天內' },
    };
  }
  const grouped = view !== 'search' && view !== 'expiring' && allProperties;
  const secondary = [
    view === 'search' || (allProperties && view === 'expiring') ? room.propertyDisplayName : '',
    lease?.hasNext ? '已簽新約' : '',
  ]
    .filter(Boolean)
    .join(' ');
  const item: SelectableItem = {
    id: rowId(row),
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
