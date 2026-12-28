import type { WorkbenchRow } from '../../../api/generated/client/model';
import { roomItem, rowStatus } from './workbench-items';

function row(
  status: NonNullable<WorkbenchRow['lease']>['status'],
  daysToEnd: number,
): WorkbenchRow {
  return {
    room: {
      id: 'a',
      number: 'A05',
      status: 'rentable',
      propertyId: 'p',
      propertyDisplayName: '和安大樓',
    },
    lease: {
      id: 'lease',
      tenantName: '陳小華',
      status,
      daysToEnd,
      startDate: '2027-01-01',
      endDate: '2027-12-31',
      hasNext: false,
    },
    allowedActions: [],
  };
}

describe('LEASE-037 workbench status', () => {
  it('shows only the inactive status for a disabled room', () => {
    const item = row('expired', -120);
    item.room.status = 'inactive';
    expect(rowStatus(item)).toEqual({ text: '已停用', color: 'default' });
  });

  it('shows the start date for an upcoming lease', () => {
    expect(rowStatus(row('upcoming', 60))).toEqual({ text: '2027-01-01 起租', color: 'default' });
  });

  it('warns through day 30 after expiry', () => {
    for (const days of [3, 30]) {
      expect(rowStatus(row('expired', -days))).toEqual({
        text: `已到期 ${days} 天`,
        color: 'warning',
      });
    }
  });

  it('shows an error after day 30', () => {
    for (const days of [31, 120]) {
      expect(rowStatus(row('expired', -days))).toEqual({
        text: `已到期 ${days} 天`,
        color: 'error',
      });
    }
  });

  it('shows remaining days through 60', () => {
    expect(rowStatus(row('active', 60))).toEqual({ text: '剩餘 60 天', color: 'default' });
  });

  it('warns on the last day', () => {
    expect(rowStatus(row('active', 0))).toEqual({ text: '今日到期', color: 'warning' });
  });

  it('omits the status otherwise', () => {
    const item = row('active', 61);
    expect(rowStatus(item)).toBeUndefined();
    delete item.lease;
    expect(rowStatus(item)).toBeUndefined();
  });
});

describe('LEASE-038 workbench headings', () => {
  it('labels the ordered sections at 90 and 91 days', () => {
    expect(roomItem(row('expired', -90), 'expiring', true).group?.name).toBe(
      '已到期或 60 天內到期',
    );
    expect(roomItem(row('expired', -91), 'expiring', false).group?.name).toBe(
      '到期超過 90 天，尚未處理',
    );
  });

  it('shows the property only for expiring leases across all properties', () => {
    const item = row('active', 12);
    expect(roomItem(item, 'expiring', true).secondary).toBe('和安大樓');
    expect(roomItem(item, 'expiring', false).secondary).toBeUndefined();
    expect(roomItem(item, 'all', false).secondary).toBeUndefined();
    expect(roomItem(item, 'all', true).secondary).toBeUndefined();
    delete item.lease;
    expect(roomItem(item, 'vacant', false).secondary).toBeUndefined();
    expect(roomItem(item, 'vacant', true).secondary).toBeUndefined();
  });

  it('omits the repeated property but keeps the next lease', () => {
    const item = row('expired', -3);
    item.lease!.hasNext = true;
    expect(roomItem(item, 'all', true)).toMatchObject({
      text: 'A05 陳小華',
      secondary: '已簽新約',
      group: { name: '和安大樓' },
    });
    expect(roomItem(item, 'expiring', true).secondary).toBe('和安大樓 已簽新約');
    expect(roomItem(item, 'expiring', false).secondary).toBe('已簽新約');
    expect(roomItem(item, 'all', false).secondary).toBe('已簽新約');
  });
});
