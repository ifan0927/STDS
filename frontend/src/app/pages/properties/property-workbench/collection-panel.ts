import { Component, input, linkedSignal } from '@angular/core';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { formatDate } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { Charge, Collection } from '../../../lease-fields/collection';
import { CollectionFields } from './collection-fields';

function collectionItems(lease: LeaseDetails): Charge[] {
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

@Component({
  selector: 'app-collection-panel',
  imports: [CollectionFields],
  templateUrl: './collection-panel.html',
})
export class CollectionPanel {
  readonly lease = input.required<LeaseDetails>();
  readonly filter = input.required<string>();
  readonly draft = linkedSignal<{ lease: LeaseDetails; filter: string }, Collection>({
    source: () => ({ lease: this.lease(), filter: this.filter() }),
    computation: ({ lease, filter }, previous): Collection => {
      const sameLease = previous?.source.lease.id === lease.id && previous.source.filter === filter;
      return new Collection(collectionItems(lease), sameLease ? previous.value : undefined);
    },
  });
}
