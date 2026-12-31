import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { NzTypographyModule } from 'ng-zorro-antd/typography';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { formatDate, formatDateTime, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';

@Component({
  selector: 'app-receipt-history',
  imports: [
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
  protected readonly charges = computed(
    () => new Map(this.lease().charges.map((charge) => [charge.id, charge])),
  );
  protected readonly cycles = cycles;
  protected readonly date = formatDate;
  protected readonly time = formatDateTime;
  protected readonly money = formatMoney;
}
