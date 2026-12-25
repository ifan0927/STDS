import {
  HttpClient,
  HttpContext,
  HttpInterceptorFn,
  HttpRequest,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { strictQuery, strictQueryInterceptor } from './strict-query';

describe('strictQueryInterceptor', () => {
  let received: HttpRequest<unknown>[];
  const record: HttpInterceptorFn = (request, next) => {
    received.push(request);
    return next(request);
  };

  beforeEach(() => {
    received = [];
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([strictQueryInterceptor, record])),
        provideHttpClientTesting(),
      ],
    });
  });

  afterEach(() => TestBed.inject(HttpTestingController).verify());

  it('passes an unmarked request on untouched', () => {
    const context = new HttpContext();
    TestBed.inject(HttpClient)
      .get('/api/v1/parties', { params: { q: 'A;2' }, context })
      .subscribe();
    TestBed.inject(HttpTestingController).expectOne('/api/v1/parties?q=A;2').flush({});
    expect(received[0].context).toBe(context);
    expect([...context.keys()]).toEqual([]);
    expect(received[0].urlWithParams).toBe('/api/v1/parties?q=A;2');
  });

  it('encodes every reserved character of a marked request', () => {
    const context = strictQuery();
    TestBed.inject(HttpClient)
      .get('/api/v1/rooms', { params: { q: 'A;2' }, context })
      .subscribe();
    TestBed.inject(HttpTestingController).expectOne('/api/v1/rooms?q=A%3B2').flush({});
    expect(received[0].urlWithParams).toBe('/api/v1/rooms?q=A%3B2');
  });
});
