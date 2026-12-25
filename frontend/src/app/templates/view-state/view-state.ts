import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzEmptyModule } from 'ng-zorro-antd/empty';
import { NzResultModule } from 'ng-zorro-antd/result';
import { NzSpinModule } from 'ng-zorro-antd/spin';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { common } from '../../core/shared-text';
import { ViewState } from '../../core/view-state';

/**
 * Shows a ViewState that is not `ready`, the same way on every screen;
 * `ready` shows nothing, since the content is the page's own.
 *
 * `notFound` is a 404 result: something is wrong with what was asked for.
 * `empty` is ng-zorro's quieter empty picture: nothing is wrong, there is
 * just nothing yet.
 */
@Component({
  selector: 'app-view-state',
  imports: [NzAlertModule, NzEmptyModule, NzResultModule, NzSpinModule, NzTypographyModule],
  templateUrl: './view-state.html',
  styleUrl: './view-state.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ViewStateDisplay {
  readonly loadingText = input<string>(common.loading);

  readonly state = input.required<ViewState>();
}
