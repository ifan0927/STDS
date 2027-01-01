import type {
  CreateReceiptsBody,
  LeaseCharge,
  LeaseDetails,
  LeaseReceipt,
} from '../../../api/generated/client/model';
import { formatDate, missing } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import type { Charge, Collection } from '../../../lease-fields/collection';

type CollectionItem = LeaseCharge | LeaseReceipt;

export function itemName(item: CollectionItem) {
  if (item.kind === 'deposit') return '押金';
  return item.cycle ? cycles[item.cycle] + '租金' : missing;
}

export function rentPeriod(item: CollectionItem) {
  return formatDate(item.startDate) + ' 至 ' + formatDate(item.endDate);
}

export function itemLabel(item: CollectionItem) {
  return item.kind === 'deposit' ? itemName(item) : `${itemName(item)} ${rentPeriod(item)}`;
}

export function collectionItems(lease: LeaseDetails): Charge[] {
  return lease.charges
    .filter((item) => item.outstandingAmount > 0)
    .sort((a, b) => {
      if (a.kind !== b.kind) return a.kind === 'deposit' ? -1 : 1;
      return (a.startDate ?? a.dueDate).localeCompare(b.startDate ?? b.dueDate);
    })
    .map((item) => ({
      id: item.id,
      item: itemName(item),
      period: item.kind === 'deposit' ? '' : rentPeriod(item),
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
