import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';

import { CreateReminder } from '../../core/create-reminder';
import { formatDateTime } from '../../core/format';
import { Panel } from '../panel/panel';

@Component({
  selector: 'app-create-reminder',
  imports: [Panel, NzAlertModule, NzButtonModule, NzFlexModule, RouterLink],
  templateUrl: './create-reminder-alert.html',
  styles: 'app-panel { display: block; margin-bottom: 24px; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CreateReminderAlert {
  protected readonly reminder = inject(CreateReminder);
  protected readonly time = formatDateTime;
}
