import { Walkthrough, scheduleStatus } from './walkthrough';
import { Charge, validAdjustment } from '../../../lease-fields/collection';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { NzInputModule } from 'ng-zorro-antd/input';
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
import { rxResource } from '@angular/core/rxjs-interop';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { LeasingService } from '../../../api/generated/client';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { formatDate, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { viewStateFor } from '../../../core/view-state';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { leaseStatus } from './workbench-items';

const labels = { active: '租用中', upcoming: '未開始', expired: '已到期' };

@Component({
  selector: 'app-lease-data',
  imports: [
    NzModalModule,
    NzInputModule,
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
  readonly leaseId = input.required<string>();
  readonly leaseChange = output<string>();
  protected readonly demo = inject(Walkthrough, { optional: true });
  protected readonly schedule = computed(() => {
    this.demo?.revision();
    return this.demo?.find(this.leaseId())?.charges.filter((c) => c.period);
  });
  protected readonly scheduleStatus = scheduleStatus;
  protected readonly adjusting = linkedSignal({
    source: this.leaseId,
    computation: (): Charge | null => null,
  });
  protected amount = '';
  protected validAmount() {
    return validAdjustment(this.amount);
  }
  protected adjust(charge: Charge) {
    if (!this.demo || charge.paid || !this.validAmount()) return;
    charge.amount = Number(this.amount);
    this.demo.refreshSchedule(this.demo.find(this.leaseId())!);
    this.demo.revision.update((v) => v + 1);
    this.adjusting.set(null);
  }
  protected readonly expanded = linkedSignal({ source: this.leaseId, computation: () => false });
  private readonly api = inject(LeasingService);
  private readonly detail = rxResource({
    params: this.leaseId,
    stream: ({ params }) => this.api.getLease(params),
  });
  protected readonly lease = computed(() => {
    this.demo?.revision();
    if (!this.detail.hasValue()) return null;
    return this.demo ? { ...this.detail.value() } : this.detail.value();
  });
  protected readonly state = computed(() => viewStateFor({ resources: [this.detail] }));
  protected readonly labels = labels;
  protected readonly date = formatDate;
  protected readonly money = formatMoney;
  protected readonly cycles = cycles;

  protected color(lease: LeaseDetails) {
    return leaseStatus(lease)?.color ?? 'default';
  }
}
