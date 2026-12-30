import {
  ChangeDetectionStrategy,
  Component,
  TemplateRef,
  ViewChild,
  computed,
  output,
  input,
} from '@angular/core';
import { Params, RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import type { RoomListItem, WorkbenchRow } from '../../../api/generated/client/model';
import { UrlValue } from '../../../core/list-query';
import { PanelActions } from '../../../templates/panel/panel-actions';
import { common, pageNames } from '../../../core/shared-text';
import { ViewState } from '../../../core/view-state';
import { NzTabsModule } from 'ng-zorro-antd/tabs';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { LeaseData } from './lease-data';
import { ActionButton } from '../../../templates/action-button/action-button';
import { Panel } from '../../../templates/panel/panel';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { roomTitle } from './workbench-items';
import { roomAction } from './room-actions';
import { RoomData } from './room-data';
import { roomDetails } from './room-details';

const noRoom: ViewState = { kind: 'empty', title: '請從左側選擇房間' };
const roomNotFound: ViewState = { kind: 'notFound', title: '找不到此房間' };

@Component({
  selector: 'app-room-panel',
  imports: [
    RouterLink,
    NzButtonModule,
    ActionButton,
    Panel,
    PanelActions,
    NzTabsModule,
    NzFlexModule,
    LeaseData,
    ViewStateDisplay,
    RoomData,
  ],
  templateUrl: './room-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomPanel {
  // Render directly in the grid item so the panel stretches to the full row height.
  @ViewChild('panel', { static: true }) readonly template!: TemplateRef<void>;
  protected readonly pageNames = pageNames;
  readonly leaseQuery = input.required<Params | null>();
  readonly roomId = input.required<UrlValue>();
  readonly selected = input.required<WorkbenchRow | null>();
  readonly listLoading = input.required<boolean>();
  readonly listFailed = input.required<boolean>();
  readonly changed = output<RoomListItem>();
  readonly tab = input<UrlValue>();
  readonly tabChange = output<string | null>();
  readonly leaseChange = output<string>();
  protected readonly defaultIndex = computed(() => (this.selected()?.lease ? 0 : 1));
  protected readonly index = computed(() =>
    this.tab() === 'room' ? 1 : this.tab() === 'lease' ? 0 : this.defaultIndex(),
  );

  protected switchTab(index: number) {
    if (index !== this.index())
      this.tabChange.emit(index === this.defaultIndex() ? null : index ? 'room' : 'lease');
  }

  protected readonly common = common;
  protected readonly roomTitle = roomTitle;
  protected readonly details = roomDetails(() => this.selected()?.room.id);

  protected readonly change = roomAction(this.details, (room) => this.changed.emit(room));
  protected readonly right = computed<ViewState>(() => {
    if (this.roomId() === undefined) return noRoom;
    if (this.selected()) return { kind: 'ready' };
    if (this.listLoading()) return { kind: 'loading' };
    if (this.listFailed()) return noRoom;
    return roomNotFound;
  });
}
