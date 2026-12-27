import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { appConfig } from '../app.config';
import { CurrentUser } from './current-user';
import { expectedUserInterceptor } from './expected-user-interceptor';

describe('expectedUserInterceptor', () => {
  const header = 'X-Expected-User';
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([expectedUserInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  function send(method: string, headers = {}) {
    TestBed.inject(HttpClient).request(method, '/api/v1/users', { headers }).subscribe();
    const request = http.expectOne('/api/v1/users');
    request.flush({});
    return request.request.headers.getAll(header);
  }

  it('omits the header until /me answers and on reads even afterwards', () => {
    TestBed.inject(CurrentUser).load().subscribe();
    const me = http.expectOne('/api/v1/me');
    expect(me.request.headers.has(header)).toBe(false);
    expect(send('POST')).toBeNull();
    expect(send('PUT', { [header]: '' })).toBeNull();
    me.flush({ userId: 'alice' });
    for (const method of ['GET', 'HEAD', 'OPTIONS']) {
      expect(send(method)).toBeNull();
    }
  });

  it('sends exactly one value from the loaded profile on every write', () => {
    TestBed.inject(CurrentUser).load().subscribe();
    http.expectOne('/api/v1/me').flush({ userId: 'alice' });
    for (const method of ['POST', 'PUT', 'PATCH', 'DELETE']) {
      expect(send(method)).toEqual(['alice']);
      expect(send(method, { 'x-expected-user': ['old', 'other'] })).toEqual(['alice']);
    }
  });
});

it('registers the expected user interceptor in the application HTTP client', () => {
  TestBed.configureTestingModule({
    providers: [...appConfig.providers, provideHttpClientTesting()],
  });
  const http = TestBed.inject(HttpTestingController);
  TestBed.inject(CurrentUser).load().subscribe();
  http.expectOne('/api/v1/me').flush({ userId: 'alice' });
  TestBed.inject(HttpClient).post('/api/v1/users', {}).subscribe();
  const post = http.expectOne({ method: 'POST', url: '/api/v1/users' });
  expect(post.request.headers.getAll('X-Expected-User')).toEqual(['alice']);
  post.flush({});
  http.verify();
});
