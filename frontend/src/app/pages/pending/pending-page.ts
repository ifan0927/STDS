import { CreateReminderAlert } from '../../templates/create-reminder/create-reminder-alert';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzResultModule } from 'ng-zorro-antd/result';

import { pageNames } from '../../core/shared-text';
import { LogoutButton } from '../../layout/logout-button/logout-button';

/**
 * 待開通: shown to a person who is logged in but has nothing to use yet,
 * either no role at all or only roles whose screens do not exist yet. Only
 * an administrator can change that.
 */
@Component({
  selector: 'app-pending-page',
  imports: [CreateReminderAlert, NzButtonModule, NzFlexModule, NzResultModule, LogoutButton],
  templateUrl: './pending-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PendingPage {
  protected readonly pageNames = pageNames;
}
