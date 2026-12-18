import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzLayoutModule } from 'ng-zorro-antd/layout';
import { NzMenuModule } from 'ng-zorro-antd/menu';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { menu } from '../../app.menu';
import { CurrentUser } from '../../core/current-user';
import { LogoutButton } from '../../layout/logout-button/logout-button';

/**
 * The frame around every screen after login: the system name and the menu
 * on the left, the person and the logout button at the top, the screen
 * itself in the middle. The menu shows the entries of app.menu.ts that the
 * backend allows. The menu folds down to its icons, so wide tables get room.
 */
@Component({
  selector: 'app-shell',
  imports: [
    RouterLink,
    RouterOutlet,
    NzFlexModule,
    NzIconModule,
    NzLayoutModule,
    NzMenuModule,
    NzTagModule,
    LogoutButton,
  ],
  templateUrl: './shell.html',
  styleUrl: './shell.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Shell {
  protected readonly user = inject(CurrentUser);
  protected readonly collapsed = signal(false);
  protected readonly entries = computed(() => menu.filter((entry) => this.user.can(entry.action)));
}
