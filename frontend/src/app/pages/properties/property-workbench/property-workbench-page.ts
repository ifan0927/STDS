import { DestroyRef } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { firstValueFrom } from 'rxjs';
import { NzMessageService } from 'ng-zorro-antd/message';
import { LeasingService } from '../../../api/generated/client';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { NzSegmentedModule } from 'ng-zorro-antd/segmented';
import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  linkedSignal,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzIconModule } from 'ng-zorro-antd/icon';
import type { RoomListItem } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { NzSelectModule } from 'ng-zorro-antd/select';

import { NzModalModule } from 'ng-zorro-antd/modal';
import { ActionButton } from '../../../templates/action-button/action-button';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { pageNames } from '../../../core/shared-text';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';
import { SelectableList } from '../../../templates/selectable-list/selectable-list';
import { RoomPanel } from './room-panel';
import { remainingOrder, type NextDue } from './next-due';
import { WorkbenchList } from './workbench-list';

const voided = '已作廢租約';
const voidRefreshFailed = '已作廢，但畫面更新失敗，請重新整理';
const refreshFailed = '畫面更新失敗，請重新整理';

@Component({
  selector: 'app-property-workbench-page',
  providers: [ConfirmDialog],
  imports: [
    NgTemplateOutlet,
    ActionButton,
    NzModalModule,
    RouterLink,
    NzButtonModule,
    NzIconModule,
    FormsModule,
    NzSelectModule,
    NzSegmentedModule,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    Panel,
    SelectableList,
    RoomPanel,
  ],
  templateUrl: './property-workbench-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyWorkbenchPage extends WorkbenchList {
  protected readonly pageNames = pageNames;
  protected readonly user = inject(CurrentUser);
  protected readonly creation = computed(() => {
    const action = 'leasing.room.create';
    if (this.allShown()) return { allowed: this.user.can(action) };
    const property = this.properties.hasValue()
      ? this.properties.value().find((item) => item.id === this.propertyId())
      : undefined;
    return {
      allowed: property?.allowedActions?.includes(action),
      reason: property?.blockedActions?.find((item) => item.action === action)?.reason,
    };
  });

  protected readonly leaseQuery = computed(() => {
    const room = this.selected()?.room;
    if (!room || !this.user.can('leasing.lease.create')) return null;
    const property = this.properties.hasValue()
      ? this.properties.value().find((item) => item.id === room.propertyId)
      : undefined;
    return property?.status === 'managed'
      ? { room: room.id, property: this.property(), view: this.view() }
      : null;
  });

  private readonly roomPanel = viewChild(RoomPanel);
  readonly panel = {
    canSwitch: () => this.roomPanel()?.canSwitch() ?? true,
    trySwitch: () => this.roomPanel()?.trySwitch() ?? true,
    canLeave: () => this.roomPanel()?.canLeave() ?? true,
  };
  protected readonly refreshCollection = () => this.refresh(true);

  private refreshVersion = 0;
  private readonly listTarget = computed(() => ({
    property: this.propertyId(),
    view: this.current(),
    search: this.search(),
  }));

  private readonly refreshTarget = computed(() => ({
    list: this.listTarget(),
    selection: this.selectedId(),
  }));

  private readonly order = linkedSignal({
    source: this.refreshTarget,
    computation: (): string[] => [],
  });

  protected rememberOrder() {
    if (this.current().value === 'due' && !this.search()) {
      // A later lease opened by URL may disappear from both lists after payment.
      this.selection.picked.set(this.selected());
      this.order.set(remainingOrder(this.left().items, this.selectedId()));
    }
  }

  protected readonly nextDue = computed<NextDue | undefined>(() => {
    const order = this.order();
    if (!order.length) return undefined;
    const listed = new Map(this.left().items.map((item) => [item.id, item]));
    for (const id of order) {
      const item = listed.get(id);
      if (item) return { text: item.text, select: () => this.selectRoom(id) };
    }
    return undefined;
  });

  // Changing the selection invalidates only the old lease, not the lists.
  async refresh(keepListsOnSwitch = false): Promise<boolean> {
    const version = ++this.refreshVersion;
    const target = this.refreshTarget();
    const [scope, filtered, search, lease] = await Promise.all([
      this.scopeRooms.prepare(),
      this.filteredRooms.prepare(),
      this.searchRooms.prepare(),
      this.roomPanel()?.refreshLease(),
    ]);
    if (version !== this.refreshVersion || target.list !== this.listTarget()) return false;
    if (!scope || !filtered || !search) return false;
    const sameSelection = target === this.refreshTarget();
    if (!sameSelection && !keepListsOnSwitch) return false;
    if (sameSelection && lease === null) return false;
    scope.apply?.();
    filtered.apply?.();
    search.apply?.();
    if (sameSelection) lease?.apply?.();
    return true;
  }

  private readonly api = inject(LeasingService);
  private readonly destroy = inject(DestroyRef);
  private readonly messages = inject(NzMessageService);

  protected readonly refreshVoid = async (
    lease: LeaseDetails,
    result: 'saved' | 'cancelled' | 'rejected',
  ) => {
    if (this.destroy.destroyed) return;
    const version = ++this.refreshVersion;
    const target = this.refreshTarget();
    const id = lease.room.id;
    const [scope, filtered, search, room, rows] = await Promise.all([
      this.scopeRooms.prepare(),
      this.filteredRooms.prepare(),
      this.searchRooms.prepare(),
      firstValueFrom(this.api.getRoom(id).pipe(takeUntilDestroyed(this.destroy))).catch(() => null),
      // Search can lose the room entirely. Its own rows also include later leases.
      firstValueFrom(this.selection.loadRoom(id).pipe(takeUntilDestroyed(this.destroy))).catch(
        () => null,
      ),
    ]);
    if (this.destroy.destroyed || version !== this.refreshVersion) return;
    const remaining = rows?.filter((row) => row.room.id === id);
    const current = remaining?.find((row) => row.lease?.id === lease.id);
    const removed = result === 'saved' || (!!remaining?.length && !current);
    const next = removed ? remaining?.[0].lease : undefined;
    const replacement =
      next && next.id !== lease.id && this.selected()?.lease?.id === lease.id
        ? await firstValueFrom(
            this.api.getLease(next.id).pipe(takeUntilDestroyed(this.destroy)),
          ).catch(() => null)
        : undefined;
    if (this.destroy.destroyed || version !== this.refreshVersion) return;
    const selected = this.selected()?.lease?.id === lease.id;
    let updated = false;
    if (
      scope &&
      filtered &&
      search &&
      room &&
      remaining?.length &&
      target.list === this.listTarget()
    ) {
      scope.apply?.();
      filtered.apply?.();
      search.apply?.();
      updated = replacement !== null && !(removed && current);
      if (selected) {
        const panel = this.roomPanel();
        if (panel && replacement) panel.replacement = replacement;
        this.selection.picked.set(current ?? remaining[0]);
        this.roomPanel()?.details.accept(room);
        if (!removed) {
          const detail = await this.roomPanel()?.refreshLease();
          if (version !== this.refreshVersion || this.destroy.destroyed) return;
          updated = !!detail;
          detail?.apply?.();
        }
      }
    }
    const showHistory = result === 'saved' && !this.tab();
    if (selected && removed && (this.lease() || showHistory)) {
      await this.router.navigate([], {
        queryParamsHandling: 'merge',
        queryParams: { lease: null, ...(showHistory ? { tab: 'lease' } : {}) },
        replaceUrl: true,
      });
    }
    if (this.destroy.destroyed) return;
    if (result === 'saved') {
      if (updated) this.messages.success(voided);
      else this.messages.warning(voidRefreshFailed);
    } else if (!updated && result === 'cancelled') this.messages.warning(refreshFailed);
  };

  protected acceptRoom(room: RoomListItem): void {
    this.refreshVersion++;
    this.scopeRooms.accept(room);
    void this.filteredRooms.refresh();
    this.searchRooms.accept(room);
  }
}
