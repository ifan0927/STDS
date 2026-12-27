import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';

import { CurrentUser } from './current-user';

const header = 'X-Expected-User';

export const expectedUserInterceptor: HttpInterceptorFn = (request, next) => {
  const writes = !['GET', 'HEAD', 'OPTIONS'].includes(request.method);
  const id = writes && inject(CurrentUser).profile()?.userId;
  const headers = id ? request.headers.set(header, id) : request.headers.delete(header);
  return next(request.clone({ headers }));
};
