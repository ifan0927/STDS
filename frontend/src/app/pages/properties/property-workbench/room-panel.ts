import {
  ChangeDetectionStrategy,
  Component,
  TemplateRef,
  ViewChild,
  computed,
  inject,
  input,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';
import { NzTagModule } from 'ng-zorro-antd/tag';
import type { RoomListItem } from '../../../api/generated/client/model';
import { formatArea, missing } from '../../../core/format';
import { UrlValue } from '../../../core/list-query';
import { common } from '../../../core/shared-text';
import { ViewState } from '../../../core/view-state';
import { PanelActions } from '../../../templates/panel/panel-actions';
import { Panel } from '../../../templates/panel/panel';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { roomStatuses, roomTypes } from '../room-labels';
import { roomTitle } from './workbench-items';
import { roomAction } from './room-actions';
import { roomDetailImports, roomDetails } from './room-details';
import { WorkbenchList } from './workbench-list';

const noRoom: ViewState = { kind: 'empty', title: '請從左側選擇房間' };
const roomNotFound: ViewState = { kind: 'notFound', title: '找不到此房間' };

@Component({
  selector: 'app-room-panel',
  imports: [
    RouterLink,
    NzButtonModule,
    NzDescriptionsModule,
    NzTagModule,
    Panel,
    PanelActions,
    ViewStateDisplay,
    roomDetailImports,
  ],
  templateUrl: './room-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomPanel {
  // Render directly in the grid item so the panel stretches to the full row height.
  @ViewChild('panel', { static: true }) readonly template!: TemplateRef<void>;
  readonly roomId = input.required<UrlValue>();
  readonly selected = input.required<RoomListItem | null>();

  private readonly list = inject(WorkbenchList);
  protected readonly common = common;
  protected readonly roomTypes = roomTypes;
  protected readonly roomStatuses = roomStatuses;
  protected readonly roomTitle = roomTitle;
  protected readonly formatArea = formatArea;
  protected readonly missing = missing;
  protected readonly details = roomDetails(() => this.selected()?.id);

  protected readonly change = roomAction(this.details, [
    this.list.scopeRooms,
    this.list.searchRooms,
  ]);
  protected readonly right = computed<ViewState>(() => {
    if (this.roomId() === undefined) return noRoom;
    if (this.selected()) return { kind: 'ready' };
    if (this.list.properties.isLoading() || this.list.scopeRooms.list.isLoading())
      return { kind: 'loading' };
    if (this.list.properties.error() || this.list.scopeRooms.list.error()) return noRoom;
    return roomNotFound;
  });
}
