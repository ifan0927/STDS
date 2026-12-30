import { Component, computed, inject, input, linkedSignal } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzTableModule } from 'ng-zorro-antd/table';
import { formatDate, formatMoney } from '../../../core/format';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';
import { Example, Payment, Walkthrough } from './walkthrough';

@Component({
  selector: 'app-payment-records',
  imports: [
    NzButtonModule,
    NzFormModule,
    NzInputModule,
    NzModalModule,
    NzTableModule,
    ListColumn,
    ListColumns,
    ListTable,
    PanelTable,
  ],
  templateUrl: './payment-records.html',
})
export class PaymentRecords {
  readonly entry = input.required<Example>();
  private readonly demo = inject(Walkthrough);
  protected readonly records = computed(() => {
    this.demo.revision();
    return [...this.entry().records];
  });
  protected readonly money = formatMoney;
  protected readonly date = formatDate;
  protected readonly selected = linkedSignal({
    source: this.entry,
    computation: (): Payment | null => null,
  });
  protected reason = '';
  protected attempted = false;

  protected open(payment: Payment) {
    this.reason = '';
    this.attempted = false;
    this.selected.set(payment);
  }

  protected confirm(payment: Payment) {
    this.attempted = true;
    if (!this.reason.trim()) return;
    this.demo.voidPayment(payment, this.reason);
    this.selected.set(null);
  }
}
