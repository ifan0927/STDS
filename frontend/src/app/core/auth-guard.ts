import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { catchError, map, of } from 'rxjs';

import { CurrentUser } from './current-user';

/**
 * Lets a person onto a screen only when the backend allows them `action`
 * (on /me). This only keeps the screens consistent; the backend still
 * checks every request.
 *
 * - /me fails (not logged in, session ended, backend unreachable): /login,
 *   the one screen that works without a session.
 * - Logged in but not allowed: /, which sends them to their first screen.
 */
export function requireAction(action: string): CanActivateFn {
  return () => {
    const user = inject(CurrentUser);
    const router = inject(Router);
    return user.load().pipe(
      map(() => (user.can(action) ? true : router.parseUrl('/'))),
      catchError(() => of(router.parseUrl('/login'))),
    );
  };
}

/** Lets in anyone who is logged in; without a session, /login. */
export const requireLogin: CanActivateFn = () => {
  const user = inject(CurrentUser);
  const router = inject(Router);
  return user.load().pipe(
    map(() => true),
    catchError(() => of(router.parseUrl('/login'))),
  );
};
