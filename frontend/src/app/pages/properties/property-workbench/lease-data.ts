import { RouterLink } from '@angular/router';
import { pageNames } from '../../../core/shared-text';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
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
  LeaseChange,
  LeaseCharge,
  LeaseChargeStatus,
  LeaseDetails,
} from '../../../api/generated/client/model';
import { formatDate, formatDateTime, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { pageNames as actionNames } from '../../../core/shared-text';
import { ViewState } from '../../../core/view-state';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { dueStatus } from '../../../lease-fields/collection';
import { leaseStatus } from './workbench-items';

import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { itemLabel } from './collection-items';
import { AdjustChargeDialog } from './adjust-charge-dialog';

function adjustmentTitle(charge: LeaseCharge) {
  return `調整應繳：${itemLabel(charge)}` as const;
}

const adjusted = (amount: number) => `已調整應繳金額為 ${formatMoney(amount)}`;
const refreshFailed = '已調整，但畫面更新失敗，請重新整理';

const labels = { active: '租用中', upcoming: '未開始', expired: '已到期', voided: '已作廢' };

const chargeLabels = {
  overdue: '逾期',
  partial: '部分已收',
  due_today: '今日到期',
  upcoming: '未到期',
  paid: '已收',
  settled: '已結清',
  waived: '免收',
} satisfies Record<LeaseChargeStatus, string>;

function rentText({ monthlyRent, nextRent }: LeaseDetails) {
  const amount = formatMoney(monthlyRent);
  return nextRent
    ? `${amount}（${formatDate(nextRent.startDate)} 起 ${formatMoney(nextRent.monthlyRent)}）`
    : amount;
}

function changeText(change: LeaseChange) {
  const { kind, changedAt, changedByName, previousMonthlyRent, newMonthlyRent } = change;
  const date = formatDateTime(changedAt).split(' ')[0];
  const parts: string[] = [];
  if (kind === 'renewal') {
    parts.push(
      `到期日 ${formatDate(change.previousEndDate)} 改為 ${formatDate(change.newEndDate)}`,
    );
  } else {
    parts.push(`自 ${formatDate(change.effectiveStart)} 起`);
  }
  if (previousMonthlyRent !== newMonthlyRent) {
    const label = kind === 'renewal' ? '月租金 ' : '';
    parts.push(`${label}${formatMoney(previousMonthlyRent)} 改為 ${formatMoney(newMonthlyRent)}`);
  }
  parts.push(changedByName);
  const action = kind === 'renewal' ? actionNames.renewLease : actionNames.adjustRent;
  return `${date} ${action}：${parts.join('，')}`;
}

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
  providers: [DialogForm],
  imports: [
    RouterLink,
    NzModalModule,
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
  protected readonly renew = pageNames.renewLease;
  readonly lease = input.required<LeaseDetails | null>();
  readonly state = input.required<ViewState>();
  readonly leaseChange = output<string>();
  protected readonly expanded = linkedSignal({
    source: computed(() => this.lease()?.id),
    computation: () => false,
  });
  protected readonly rentText = rentText;
  protected readonly changeText = changeText;
  protected readonly showAll = linkedSignal({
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

  readonly blocked = input.required<boolean>();
  readonly refresh = input.required<(changedLeaseId?: string) => Promise<boolean>>();
  private readonly dialog = inject(DialogForm);
  private readonly messages = inject(NzMessageService);
  protected readonly canAdjust = (charge: LeaseCharge) =>
    charge.allowedActions.includes('leasing.charge.adjust');

  protected adjust(lease: LeaseDetails, charge: LeaseCharge) {
    const refresh = this.refresh();
    this.dialog.open({
      title: adjustmentTitle(charge),
      content: AdjustChargeDialog,
      data: {
        leaseId: lease.id,
        charge,
        refresh,
        currentAmount: () =>
          this.charges().find((item) => item.id === charge.id)?.amountDue ?? charge.amountDue,
      },
      saved: async (amount) => {
        if (await refresh(lease.id)) this.messages.success(adjusted(amount));
        else this.messages.warning(refreshFailed);
      },
    });
  }

  protected color({ status, startDate, daysToEnd }: LeaseDetails) {
    if (status === 'voided') return 'default';
    return leaseStatus({ status, startDate, daysToEnd })?.color ?? 'default';
  }
}
