import { ChangeDetectionStrategy, Component } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzResultModule } from 'ng-zorro-antd/result';

import { LogoutButton } from '../../layout/logout-button/logout-button';

/**
 * 待開通: shown to a person who is logged in but has no role yet. Only an
 * administrator can give them one.
 */
@Component({
  selector: 'app-pending-page',
  imports: [NzButtonModule, NzFlexModule, NzResultModule, LogoutButton],
  templateUrl: './pending-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PendingPage {}
