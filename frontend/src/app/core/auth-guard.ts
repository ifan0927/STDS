import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { catchError, map, of } from 'rxjs';

import { CurrentUser } from './current-user';

/**
 * Lets a person into the app only when they are logged in and have at least
 * one role.
 *
 * - /me fails (not logged in, session ended, backend unreachable): /login,
 *   the one screen that works without a session.
 * - Logged in without roles: /pending, which asks them to contact an
 *   administrator.
 */
export const authGuard: CanActivateFn = () => {
  const user = inject(CurrentUser);
  const router = inject(Router);
  return user.load().pipe(
    map((me) => (me.roles.length > 0 ? true : router.parseUrl('/pending'))),
    catchError(() => of(router.parseUrl('/login'))),
  );
};
