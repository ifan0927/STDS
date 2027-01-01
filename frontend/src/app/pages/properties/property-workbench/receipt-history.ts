import { ChangeDetectionStrategy, Component, computed, input, inject } from '@angular/core';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { NzTypographyModule } from 'ng-zorro-antd/typography';
import type { LeaseDetails, LeaseReceipt } from '../../../api/generated/client/model';
import { formatDate, formatDateTime, formatMoney } from '../../../core/format';
import { itemLabel, itemName, rentPeriod } from './collection-items';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';

import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { RowActions } from '../../../templates/list/row-actions';
import { VoidReceiptDialog } from './void-receipt-dialog';

function title(receipt: LeaseReceipt) {
  return `作廢收款：${itemLabel(receipt)} ${formatMoney(receipt.amount)}` as const;
}

const success = '已作廢';
const refreshFailed = '已作廢，但畫面更新失敗，請重新整理';

@Component({
  providers: [DialogForm],
  selector: 'app-receipt-history',
  imports: [
    NzButtonModule,
    NzModalModule,
    RowActions,
    NzTableModule,
    NzTagModule,
    NzTypographyModule,
    ListColumn,
    ListColumns,
    ListTable,
    PanelTable,
  ],
  templateUrl: './receipt-history.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReceiptHistory {
  readonly lease = input.required<LeaseDetails>();
  protected readonly itemName = itemName;
  protected readonly rentPeriod = rentPeriod;
  protected readonly date = formatDate;
  protected readonly time = formatDateTime;
  protected readonly money = formatMoney;

  readonly blocked = input.required<boolean>();
  readonly refresh = input.required<(changedLeaseId?: string) => Promise<boolean>>();
  private readonly dialog = inject(DialogForm);
  private readonly messages = inject(NzMessageService);
  protected readonly canVoid = (receipt: LeaseReceipt) =>
    receipt.allowedActions.includes('leasing.receipt.void');
  protected readonly hasActions = computed(() => this.lease().receipts.some(this.canVoid));

  protected open(receipt: LeaseReceipt) {
    const lease = this.lease();
    const refresh = this.refresh();
    this.dialog.open({
      title: title(receipt),
      content: VoidReceiptDialog,
      data: {
        leaseId: lease.id,
        receiptId: receipt.id,
        settled: lease.charges.some((c) => c.id === receipt.chargeId && c.status === 'settled'),
        refresh,
      },
      saved: async () => {
        if (await refresh(lease.id)) this.messages.success(success);
        else this.messages.warning(refreshFailed);
      },
    });
  }
}
