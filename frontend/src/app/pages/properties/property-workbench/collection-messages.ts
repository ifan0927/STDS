import type { LeaseDetails } from '../../../api/generated/client/model';
import { formatMoney } from '../../../core/format';
import type { Collection } from '../../../lease-fields/collection';

export function receiptMessage(lease: LeaseDetails, amount: number, settled: number) {
  const paid = `已收 ${lease.room.number} ${lease.tenant.name} ${formatMoney(amount)}`;
  return settled ? `${paid}，差額 ${formatMoney(settled)} 已結清` : paid;
}

export function withBalance(paid: string, draft: Collection) {
  const due = draft.rows.filter((row) => row.days >= 0);
  const rent = due.filter((row) => row.charge.period).reduce((sum, row) => sum + row.remaining, 0);
  const deposit = due.find((row) => !row.charge.period)?.remaining;
  const remaining = [
    rent && '租金 ' + formatMoney(rent),
    deposit && '押金 ' + formatMoney(deposit),
  ].filter(Boolean);
  return remaining.length ? paid + '，尚有' + remaining.join('、') + ' 未收' : paid;
}
