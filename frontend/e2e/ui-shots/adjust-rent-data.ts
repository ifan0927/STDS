import type { LeasePreview } from '../../src/app/api/generated/client/model';
import { renewalData } from './renewal-data';

export const action = 'leasing.lease.adjust_rent';
export const outdated = '租約資料已變更，請重新確認變更前後對照';
export const today = '2026-06-01T00:00:00+08:00';

export function withoutPeriods(reason?: string) {
  const { lease } = adjustmentData();
  lease.allowedActions = [];
  lease.blockedActions = reason ? [{ action, reason }] : [];
  lease.charges.forEach((c) => (c.allowedActions = []));
  return lease;
}

export function adjustmentData(mixed = false) {
  const { lease } = renewalData('normal');
  lease.allowedActions = [action];
  const charges = lease.charges;
  for (const c of charges.slice(5, 12)) {
    if (mixed && [charges[8], charges[9]].includes(c)) continue;
    c.allowedActions = [action];
    c.receivedAmount = 0;
    c.status = 'upcoming';
    c.outstandingAmount = c.amountDue;
  }
  const august = charges[7];
  if (mixed) {
    august.adjustedAt = '2026-05-20T00:00:00Z';
    august.amountDue = august.outstandingAmount = 5000;
  }
  function preview(monthlyRent = 6000): LeasePreview {
    const changed = charges.slice(6, 12).filter((c) => c.allowedActions.length && !c.adjustedAt);
    return {
      replacedChargeIds: changed.map((c) => c.id),
      newPeriods: changed.map((c) => ({
        startDate: c.startDate!,
        endDate: c.endDate!,
        dueDate: c.dueDate,
        monthlyRent,
        amountDue: monthlyRent,
        supplement: false,
        merged: false,
      })),
      keptAdjustedChargeIds: mixed ? [august.id] : [],
      withReceipts: mixed ? 2 : 0,
      totalAmount: charges
        .slice(0, 12)
        .reduce((sum, c) => sum + (changed.includes(c) ? monthlyRent : c.amountDue), 0),
      previewToken: 'verified',
      allowedActions: [],
    };
  }
  return { lease, preview };
}
