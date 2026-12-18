import { HttpErrorResponse, HttpInterceptorFn, HttpStatusCode } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, throwError } from 'rxjs';

/**
 * Sends the browser to /login when the backend answers 401: the session
 * has ended (logged out elsewhere, expired, or the person was deactivated).
 * The error still reaches the caller, so a screen waiting on the request
 * stops waiting.
 */
export const unauthorizedInterceptor: HttpInterceptorFn = (request, next) => {
  const router = inject(Router);
  return next(request).pipe(
    catchError((error: unknown) => {
      if (error instanceof HttpErrorResponse && error.status === HttpStatusCode.Unauthorized) {
        void router.navigateByUrl('/login');
      }
      return throwError(() => error);
    }),
  );
};
