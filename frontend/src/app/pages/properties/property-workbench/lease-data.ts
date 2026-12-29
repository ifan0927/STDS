import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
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

const labels = { active: '租用中', upcoming: '未開始', expired: '已到期' };

@Component({
  selector: 'app-lease-data',
  imports: [NzAlertModule, NzDescriptionsModule, NzFlexModule, NzTagModule, ViewStateDisplay],
  templateUrl: './lease-data.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LeaseData {
  readonly leaseId = input.required<string>();
  private readonly api = inject(LeasingService);
  private readonly detail = rxResource({
    params: this.leaseId,
    stream: ({ params }) => this.api.getLease(params),
  });
  protected readonly lease = computed(() => (this.detail.hasValue() ? this.detail.value() : null));
  protected readonly state = computed(() => viewStateFor({ resources: [this.detail] }));
  protected readonly labels = labels;
  protected readonly date = formatDate;
  protected readonly money = formatMoney;
  protected readonly cycles = cycles;

  protected color(lease: LeaseDetails) {
    if (lease.status === 'expired') return lease.daysToEnd < -30 ? 'error' : 'warning';
    if (lease.status === 'upcoming') return 'default';
    return lease.daysToEnd === 0 ? 'warning' : lease.daysToEnd <= 60 ? 'default' : 'success';
  }
}
