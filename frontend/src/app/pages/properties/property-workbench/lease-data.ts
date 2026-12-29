import { ChangeDetectionStrategy, Component, input, linkedSignal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import type { RentCycle, WorkbenchLease } from '../../../api/generated/client/model';
import { formatDate, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import type { ViewState } from '../../../core/view-state';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { PanelTable } from '../../../templates/panel-table/panel-table';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';

// Walkthrough only: the workbench fixture carries the detail until the API is available.
export interface WalkthroughLease extends WorkbenchLease {
  state?: ViewState;
  detail?: {
    cycle: RentCycle;
    monthlyRent: number;
    amountDue: number;
    deposit: number;
    receipt?: { method: 'cash' | 'transfer'; date: string; receivedBy: string };
    phones: string[];
    maskedId: string;
    periodCount: number;
    totalAmount: number;
    periods: { dueDate: string; amountDue: number }[];
    others: WorkbenchLease[];
  };
}

const labels = { active: '租用中', upcoming: '未開始', expired: '已到期' };

@Component({
  selector: 'app-lease-data',
  imports: [
    NzAlertModule,
    NzButtonModule,
    NzDescriptionsModule,
    NzFlexModule,
    NzTagModule,
    ViewStateDisplay,
    NzTableModule,
    ListColumn,
    ListColumns,
    ListTable,
    PanelTable,
    RowActions,
    RouterLink,
  ],
  templateUrl: './lease-data.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LeaseData {
  readonly lease = input.required<WalkthroughLease>();
  protected readonly labels = labels;
  protected readonly date = formatDate;
  protected readonly money = formatMoney;
  protected readonly cycles = cycles;
  protected readonly expanded = linkedSignal({ source: this.lease, computation: () => false });

  protected color(lease: WorkbenchLease) {
    if (lease.status === 'expired') return lease.daysToEnd < -30 ? 'error' : 'warning';
    if (lease.status === 'upcoming') return 'default';
    return lease.daysToEnd === 0 ? 'warning' : lease.daysToEnd <= 60 ? 'default' : 'success';
  }
}
