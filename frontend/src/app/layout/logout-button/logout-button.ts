import { ChangeDetectionStrategy, Component } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzIconModule } from 'ng-zorro-antd/icon';

/**
 * Ends the session; the browser then lands on /login.
 *
 * /auth/logout belongs to the login flow, not the API contract, so it is a
 * form post instead of a call through the generated client. Do not import
 * Angular's forms modules here: they would take over the form's submit.
 */
@Component({
  selector: 'app-logout-button',
  imports: [NzButtonModule, NzIconModule],
  templateUrl: './logout-button.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LogoutButton {}
