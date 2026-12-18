import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRouteSnapshot,
  GuardResult,
  MaybeAsync,
  provideRouter,
  RouterStateSnapshot,
} from '@angular/router';
import { firstValueFrom, isObservable, Observable } from 'rxjs';

import type { Me } from '../api/generated/client/model';
import { authGuard } from './auth-guard';

const person: Me = {
  userId: 'u1',
  email: 'amy@example.com',
  displayName: 'Amy',
  roles: ['admin'],
  allowedActions: ['platform.user.list'],
};

describe('authGuard', () => {
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // Runs the guard and answers its /me request with `answer`.
  async function runGuard(answer: (request: TestRequest) => void) {
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot),
    );
    const decision = firstValueFrom(asObservable(result));
    answer(http.expectOne('/api/v1/me'));
    return decision;
  }

  it('sends a person who is not logged in to /login', async () => {
    const decision = await runGuard((me) =>
      me.flush(null, { status: 401, statusText: 'Unauthorized' }),
    );
    expect(String(decision)).toBe('/login'); // a UrlTree prints as its URL
  });

  it('sends a logged-in person without roles to /pending', async () => {
    const decision = await runGuard((me) => me.flush({ ...person, roles: [] }));
    expect(String(decision)).toBe('/pending');
  });

  it('lets a logged-in person with a role in', async () => {
    const decision = await runGuard((me) => me.flush(person));
    expect(decision).toBe(true);
  });
});

function asObservable(result: MaybeAsync<GuardResult>): Observable<GuardResult> {
  if (!isObservable(result)) {
    throw new Error('authGuard is expected to return an Observable');
  }
  return result;
}
