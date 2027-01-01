import {
  ComparisonDate,
  ComparisonScroll,
  StickyHeader,
} from '../../../templates/panel-table/comparison-scroll';
import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTableModule } from 'ng-zorro-antd/table';

import { formatDate, formatMoney } from '../../../core/format';
import { common } from '../../../core/shared-text';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { Panel } from '../../../templates/panel/panel';
import { PanelTable } from '../../../templates/panel-table/panel-table';

export interface RentComparison {
  periods: readonly {
    startDate: string;
    endDate: string;
    before: number | null;
    after: number;
    note?: string;
  }[];
  totalAmount: number;
  paidPeriods: number | 'unchanged';
}

const waived = '免收';

@Component({
  selector: 'app-rent-comparison-panel',
  imports: [
    ComparisonDate,
    ComparisonScroll,
    StickyHeader,
    NzAlertModule,
    NzFlexModule,
    NzTableModule,
    ListColumn,
    ListColumns,
    ListTable,
    Panel,
    PanelTable,
  ],
  templateUrl: './rent-comparison-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RentComparisonPanel {
  readonly result = input<RentComparison>();
  readonly loading = input(false);
  readonly failure = input('');
  protected readonly common = common;
  protected readonly date = formatDate;

  protected money(amount: number | null): string {
    return amount === 0 ? waived : formatMoney(amount);
  }
}
