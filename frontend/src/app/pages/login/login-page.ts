import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzIconModule } from 'ng-zorro-antd/icon';
import { NzResultModule } from 'ng-zorro-antd/result';

/**
 * The login screen. The backend runs the Google login (/auth/login) and,
 * when it fails, comes back here with only an error code: /login?error=<code>.
 */
@Component({
  selector: 'app-login-page',
  imports: [NzAlertModule, NzButtonModule, NzIconModule, NzResultModule],
  templateUrl: './login-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LoginPage {
  /** The `?error=` query parameter, bound by the router. */
  readonly error = input<string>();
}
