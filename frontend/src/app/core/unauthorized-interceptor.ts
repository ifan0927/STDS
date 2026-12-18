import { HttpErrorResponse, HttpInterceptorFn, HttpStatusCode } from '@angular/common/http';
import { DOCUMENT, inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';

/**
 * Loads /login as a full page when the backend answers 401: the session
 * has ended (logged out elsewhere, expired, or the person was deactivated).
 * The error still reaches the caller, so a screen waiting on the request
 * stops waiting.
 *
 * A full page load, like logout, drops everything in memory. A router
 * navigation would keep CurrentUser's old /me, and the guards would let
 * the person back in with it.
 *
 * This cannot loop: the login page calls no API. When the 401 answers a
 * guard's /me, the guard also sends the router to /login; both end on the
 * same page, and the full load replaces the app anyway.
 */
export const unauthorizedInterceptor: HttpInterceptorFn = (request, next) => {
  const location = inject(DOCUMENT).location;
  return next(request).pipe(
    catchError((error: unknown) => {
      if (error instanceof HttpErrorResponse && error.status === HttpStatusCode.Unauthorized) {
        location.assign('/login');
      }
      return throwError(() => error);
    }),
  );
};
