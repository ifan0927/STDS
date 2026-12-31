import { Component, computed, input } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { cycles } from '../../../core/room-rent';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { formatDate, formatMoney } from '../../../core/format';
import { Charge, Collection, dueStatus } from '../../../lease-fields/collection';
import { CollectionAmountField } from '../../../lease-fields/collection-amount';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';

function collectionItems(lease: LeaseDetails): Charge[] {
  return lease.charges
    .filter((item) => item.outstandingAmount > 0)
    .sort((a, b) => {
      if (a.kind !== b.kind) return a.kind === 'deposit' ? -1 : 1;
      return (a.startDate ?? a.dueDate).localeCompare(b.startDate ?? b.dueDate);
    })
    .map((item) => ({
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
  imports: [
    FormsModule,
    NzButtonModule,
    NzFlexModule,
    NzFormModule,
    NzInputModule,
    NzRadioModule,
    NzTableModule,
    NzTagModule,
    CollectionAmountField,
    ListColumn,
    ListColumns,
    ListTable,
    PanelTable,
  ],
  templateUrl: './collection-panel.html',
})
export class CollectionPanel {
  readonly lease = input.required<LeaseDetails>();
  readonly filter = input.required<string>();
  readonly money = formatMoney;
  readonly status = dueStatus;
  readonly draft = computed(() => {
    this.filter();
    return new Collection(collectionItems(this.lease()));
  });
}
