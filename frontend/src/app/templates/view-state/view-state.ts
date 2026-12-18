import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzResultModule } from 'ng-zorro-antd/result';
import { NzSpinModule } from 'ng-zorro-antd/spin';

import { ViewState } from '../../core/view-state';

/**
 * Shows a ViewState that is not `ready`, the same way on every screen;
 * `ready` shows nothing, since the content is the page's own.
 */
@Component({
  selector: 'app-view-state',
  imports: [NzAlertModule, NzResultModule, NzSpinModule],
  templateUrl: './view-state.html',
  styleUrl: './view-state.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ViewStateDisplay {
  readonly state = input.required<ViewState>();
}
