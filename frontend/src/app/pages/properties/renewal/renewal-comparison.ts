import type { LeaseDetails, LeasePreview } from '../../../api/generated/client/model';
import { formatMoney } from '../../../core/format';
import type { RentComparison } from '../rent-comparison/rent-comparison-panel';

export function comparison(lease: LeaseDetails, preview: LeasePreview): RentComparison {
  const replaced = lease.charges.filter((c) => preview.replacedChargeIds.includes(c.id));
  const periods = preview.newPeriods.map(
    ({ startDate, endDate, amountDue, merged, supplement }) => {
      const old = replaced.find((c) => c.startDate === startDate);
      const notes = [];
      if (supplement) notes.push('補足本期，依原租金');
      if (merged) notes.push('併為完整一期');
      if (old?.adjustedAt) notes.push(`原手動調整為 ${formatMoney(old.amountDue)}，不保留`);
      return {
        startDate,
        endDate,
        before: old?.amountDue ?? null,
        after: amountDue,
        note: notes.join('，') || undefined,
      };
    },
  );
  return { periods, totalAmount: preview.totalAmount, paidPeriods: 'unchanged' };
}
