import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';

import { CurrentUser } from '../../core/current-user';
import { readProblem } from '../../core/problem';

/** Ends the session; on success the browser lands on /login. */
@Component({
  selector: 'app-logout-button',
  imports: [NzButtonModule, NzIconModule],
  templateUrl: './logout-button.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LogoutButton {
  private readonly user = inject(CurrentUser);
  private readonly message = inject(NzMessageService);
  protected readonly busy = signal(false);

  protected logout(): void {
    this.busy.set(true);
    this.user.logout().subscribe({
      error: (error: unknown) => {
        this.busy.set(false);
        this.message.error(readProblem(error).message);
      },
    });
  }
}
