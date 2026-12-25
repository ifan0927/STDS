import {
  HttpContext,
  HttpContextToken,
  HttpInterceptorFn,
  HttpParams,
  HttpUrlEncodingCodec,
} from '@angular/common/http';

const strict = new HttpContextToken(() => false);

/**
 * For requests whose query values are free text. Angular's default codec
 * leaves `;` (and `@ : $ , = ? /`) unencoded, and the Go backend drops any
 * query pair with a bare `;`, so `q=A;2` would arrive as no `q` at all.
 */
export const strictQuery = (): HttpContext => new HttpContext().set(strict, true);

class StrictCodec extends HttpUrlEncodingCodec {
  override encodeKey(key: string): string {
    return encodeURIComponent(key);
  }

  override encodeValue(value: string): string {
    return encodeURIComponent(value);
  }
}

/** Encodes every reserved character in the query of requests marked with strictQuery(). */
export const strictQueryInterceptor: HttpInterceptorFn = (request, next) => {
  if (!request.context.has(strict)) return next(request);
  let params = new HttpParams({ encoder: new StrictCodec() });
  for (const key of request.params.keys()) {
    for (const value of request.params.getAll(key) ?? []) params = params.append(key, value);
  }
  return next(request.clone({ params }));
};
