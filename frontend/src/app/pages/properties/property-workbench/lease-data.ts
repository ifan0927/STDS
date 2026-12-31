import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  linkedSignal,
  output,
} from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTypographyModule } from 'ng-zorro-antd/typography';
import { PanelTable } from '../../../templates/panel-table/panel-table';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { RowActions } from '../../../templates/list/row-actions';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTagModule } from 'ng-zorro-antd/tag';
import type {
  LeaseCharge,
  LeaseChargeStatus,
  LeaseDetails,
} from '../../../api/generated/client/model';
import { formatDate, formatDateTime, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { ViewState } from '../../../core/view-state';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { dueStatus } from '../../../lease-fields/collection';
import { leaseStatus } from './workbench-items';

const labels = { active: '租用中', upcoming: '未開始', expired: '已到期' };

const chargeLabels = {
  overdue: '逾期',
  partial: '部分已收',
  due_today: '今日到期',
  upcoming: '未到期',
  paid: '已收',
  settled: '已結清',
  waived: '免收',
} satisfies Record<LeaseChargeStatus, string>;

function summary(charges: LeaseCharge[]) {
  const counts = new Map<LeaseChargeStatus, number>();
  for (const { status } of charges) counts.set(status, (counts.get(status) ?? 0) + 1);
  return (Object.keys(chargeLabels) as LeaseChargeStatus[])
    .filter((status) => counts.has(status))
    .map((status) => `${chargeLabels[status]} ${counts.get(status)} 筆`)
    .join('，');
}

function chargeTag(charge: LeaseCharge) {
  const { status, overdueDays } = charge;
  if (status === 'overdue') {
    return { text: `逾期 ${overdueDays} 天`, color: dueStatus(overdueDays).color };
  }
  const colors = {
    partial: 'default',
    due_today: 'warning',
    upcoming: 'default',
    paid: 'default',
    settled: 'default',
    waived: 'default',
  };
  return { text: chargeLabels[status], color: colors[status] };
}

@Component({
  selector: 'app-lease-data',
  imports: [
    NzButtonModule,
    NzTableModule,
    NzTypographyModule,
    PanelTable,
    ListColumn,
    ListColumns,
    ListTable,
    RowActions,
    NzAlertModule,
    NzDescriptionsModule,
    NzFlexModule,
    NzTagModule,
    ViewStateDisplay,
  ],
  templateUrl: './lease-data.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LeaseData {
  readonly lease = input.required<LeaseDetails | null>();
  readonly state = input.required<ViewState>();
  readonly leaseChange = output<string>();
  protected readonly expanded = linkedSignal({
    source: computed(() => this.lease()?.id),
    computation: () => false,
  });
  protected readonly charges = computed(() => {
    const charges = this.lease()?.charges ?? [];
    const deposit = charges.at(-1);
    return deposit?.kind === 'deposit' ? [deposit, ...charges.slice(0, -1)] : charges;
  });
  protected readonly depositOutstanding = computed(
    () => this.charges().find((charge) => charge.kind === 'deposit')?.outstandingAmount,
  );
  protected readonly summary = computed(() => summary(this.charges()));
  protected readonly tag = chargeTag;
  protected readonly adjustedDate = (iso: string) => formatDateTime(iso).split(' ')[0];
  protected readonly labels = labels;
  protected readonly date = formatDate;
  protected readonly money = formatMoney;
  protected readonly cycles = cycles;

  protected color(lease: LeaseDetails) {
    return leaseStatus(lease)?.color ?? 'default';
  }
}
