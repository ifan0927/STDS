import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  InjectionToken,
  signal,
} from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzLayoutModule } from 'ng-zorro-antd/layout';
import { NzMenuModule } from 'ng-zorro-antd/menu';

import { groupMenu, menu } from '../../app.menu';
import { CurrentUser } from '../../core/current-user';
import { LogoutButton } from '../../layout/logout-button/logout-button';

export const SHELL_MENU = new InjectionToken('Shell menu', { factory: () => menu });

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
    LogoutButton,
  ],
  templateUrl: './shell.html',
  styleUrl: './shell.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Shell {
  private readonly menu = inject(SHELL_MENU);
  protected readonly user = inject(CurrentUser);
  protected readonly collapsed = signal(false);
  protected readonly entries = computed(() =>
    groupMenu(this.menu.filter((entry) => this.user.can(entry.action))),
  );
}
