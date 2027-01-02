import type { LeaseDetails, LeasePreview } from '../../../api/generated/client/model';
import type { RentComparison } from '../rent-comparison/rent-comparison-panel';

const message = '此期別已有收款或已變更，請重新選擇';
export const unavailablePeriod = {
  message,
  fieldErrors: [{ field: 'fromChargeId', message }],
};

const action = 'leasing.lease.adjust_rent';

export function blockedReason(lease: LeaseDetails) {
  return (
    lease.blockedActions.find((item) => item.action === action)?.reason || '沒有可選擇的起始期別'
  );
}

export function selectable(lease: LeaseDetails) {
  return lease.charges.filter((c) => c.allowedActions.includes(action));
}

export function comparison(lease: LeaseDetails, preview: LeasePreview): RentComparison {
  const replaced = lease.charges.filter((c) => preview.replacedChargeIds.includes(c.id));
  const changed = preview.newPeriods.map(({ startDate, endDate, amountDue }) => ({
    startDate,
    endDate,
    before: replaced.find((c) => c.startDate === startDate)?.amountDue ?? null,
    after: amountDue,
  }));
  const kept = lease.charges
    .filter((c) => preview.keptAdjustedChargeIds.includes(c.id))
    .map((c) => ({
      startDate: c.startDate!,
      endDate: c.endDate!,
      before: c.amountDue,
      after: c.amountDue,
      note: '手動調整過，予以保留',
    }));
  return {
    periods: [...changed, ...kept].sort((a, b) => a.startDate.localeCompare(b.startDate)),
    totalAmount: preview.totalAmount,
    paidPeriods: preview.withReceipts,
  };
}
