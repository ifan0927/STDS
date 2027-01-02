import { addMonths, endOfMonth, formatISO } from 'date-fns';
import type { LeasePreview, LeasePreviewPeriod } from '../../src/app/api/generated/client/model';
import { leaseDetails } from './fixtures';
import { leaseData } from './lease-data';

export const id = '0193f0a0-0000-7000-8000-000000001005';
export const action = 'leasing.lease.renew';
export const overlap = '與下一份租約重疊';
export const blocked = '已有新的收款，請確認更新後的對照再儲存。';
export const failure = '無法讀取對照，請修改欄位後再試。';

export function renewalData(key: string) {
  const partial = ['paid', 'merge', 'blocked'].includes(key);
  const waived = key === 'waived';
  const room = { ...leaseData('1').room, number: 'A05' };
  const lease = leaseDetails(
    {
      id,
      startDate: '2026-01-01',
      endDate: partial ? '2026-03-11' : waived ? '2026-01-30' : '2026-12-31',
      tenantName: '王小明',
      status: 'active',
      daysToEnd: 12,
      hasNext: key === 'overlap',
    },
    room,
  );
  lease.allowedActions = [action];
  lease.monthlyRent = 5700;
  if (partial || waived) {
    lease.charges = lease.charges.slice(0, partial ? 3 : 1);
    const last = lease.charges.at(-1)!;
    last.endDate = lease.endDate;
    if (waived) last.monthlyRent = last.amountDue = last.originalAmount = 5815;
    else {
      last.originalAmount = last.amountDue = last.receivedAmount = 2123;
      if (key !== 'paid') {
        last.adjustedAt = '2026-03-01T00:00:00Z';
        last.amountDue = last.outstandingAmount = 2000;
        last.receivedAmount = 0;
        last.status = 'overdue';
      }
    }
  }
  let attempted = false;
  function preview(endDate: string, monthlyRent: number): LeasePreview {
    const newPeriods: LeasePreviewPeriod[] = [];
    const replacedChargeIds: string[] = [];
    const date = (value: Date) => formatISO(value, { representation: 'date' });
    const raised = monthlyRent === 6000;
    function period(
      startDate: string,
      endDate: string,
      amountDue: number,
      supplement = false,
      merged = false,
    ) {
      newPeriods.push({
        startDate,
        endDate,
        dueDate: startDate,
        monthlyRent,
        amountDue,
        supplement,
        merged,
      });
    }
    function months(first: number, count: number) {
      for (let i = first; i < first + count; i++) {
        const start = addMonths(new Date(2026, 0, 1), i);
        period(date(start), date(endOfMonth(start)), monthlyRent);
      }
    }
    function result(totalAmount: number): LeasePreview {
      return {
        newPeriods,
        replacedChargeIds,
        totalAmount,
        keptAdjustedChargeIds: [],
        withReceipts: 2,
        previewToken: attempted ? 'updated' : 'initial',
        allowedActions: [],
      };
    }
    if (partial) {
      const paid = key === 'paid' || attempted;
      if (!paid) replacedChargeIds.push(lease.charges[2].id);
      period(paid ? '2026-03-12' : '2026-03-01', '2026-03-31', paid ? 3677 : 5800, paid, !paid);
      months(3, 11);
      period('2027-03-01', endDate, raised ? 2200 : 2123);
      if (attempted) return result(raised ? 85477 : 83200);
      return result(raised ? 85600 : 83323);
    }
    if (waived) {
      period('2026-01-31', '2026-01-31', 0, true);
      months(1, 11);
      period('2027-01-01', endDate, 5815);
      return result(75595);
    }
    if (endDate === '2031-12-31') {
      months(12, 60);
      return result(417600);
    }
    if (endDate === '2027-06-30') {
      months(12, 6);
      return result(104400);
    }
    months(12, 12);
    return result(raised ? 141600 : 139200);
  }
  function save() {
    if (attempted) return 'success';
    attempted = true;
    return key;
  }
  return { room, lease, preview, save };
}
