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

  protected acceptRoom(room: RoomListItem): void {
    this.refreshVersion++;
    this.scopeRooms.accept(room);
    void this.filteredRooms.refresh();
    this.searchRooms.accept(room);
  }
}
