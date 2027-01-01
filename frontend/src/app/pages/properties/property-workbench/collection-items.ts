import type { CreateReceiptsBody, LeaseDetails } from '../../../api/generated/client/model';
import { formatDate } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import type { Charge, Collection } from '../../../lease-fields/collection';

export function collectionItems(lease: LeaseDetails): Charge[] {
  return lease.charges
    .filter((item) => item.outstandingAmount > 0)
    .sort((a, b) => {
      if (a.kind !== b.kind) return a.kind === 'deposit' ? -1 : 1;
      return (a.startDate ?? a.dueDate).localeCompare(b.startDate ?? b.dueDate);
    })
    .map((item) => ({
      id: item.id,
      item: item.kind === 'deposit' ? '押金' : cycles[lease.cycle] + '租金',
      period:
        item.kind === 'deposit'
          ? ''
          : formatDate(item.startDate) + ' 至 ' + formatDate(item.endDate),
      due: formatDate(item.dueDate),
      amount: item.amountDue,
      original: item.originalAmount,
      paid: item.receivedAmount,
      settled: item.status === 'settled',
    }));
}

export function requestBody(form: Collection): CreateReceiptsBody {
  return {
    method: form.method === '現金' ? 'cash' : 'transfer',
    receivedDate: form.date,
    items: form.selected.map((row) => ({
      chargeId: row.charge.id,
      amount: row.amount,
      ...(row.settle && { settle: true }),
    })),
  };
}
