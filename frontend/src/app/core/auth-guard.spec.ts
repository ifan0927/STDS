import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRouteSnapshot,
  CanActivateFn,
  GuardResult,
  MaybeAsync,
  provideRouter,
  RouterStateSnapshot,
} from '@angular/router';
import { firstValueFrom, isObservable, Observable } from 'rxjs';

import type { Me } from '../api/generated/client/model';
import { requireAction, requireLogin } from './auth-guard';

const person: Me = {
  userId: 'u1',
  email: 'amy@example.com',
  displayName: 'Amy',
  roles: ['admin'],
  allowedActions: ['platform.user.list'],
};

describe('the route guards', () => {
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // Runs `guard` and answers its /me request with `answer`.
  async function runGuard(guard: CanActivateFn, answer: (request: TestRequest) => void) {
    const result = TestBed.runInInjectionContext(() =>
      guard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot),
    );
    const decision = firstValueFrom(asObservable(result));
    answer(http.expectOne('/api/v1/me'));
    return decision;
  }

  const notLoggedIn = (me: TestRequest) =>
    me.flush(null, { status: 401, statusText: 'Unauthorized' });

  describe('requireAction', () => {
    const listGuard = requireAction('platform.user.list');

    it('sends a person who is not logged in to /login', async () => {
      const decision = await runGuard(listGuard, notLoggedIn);
      expect(String(decision)).toBe('/login'); // a UrlTree prints as its URL
    });

    it('sends a logged-in person without roles to /, which picks their first screen', async () => {
      const decision = await runGuard(listGuard, (me) =>
        me.flush({ ...person, roles: [], allowedActions: [] }),
      );
      expect(String(decision)).toBe('/');
    });

    it('sends a person whose roles do not allow the action to /', async () => {
      const decision = await runGuard(listGuard, (me) =>
        me.flush({ ...person, roles: ['leasing_staff'], allowedActions: [] }),
      );
      expect(String(decision)).toBe('/');
    });

    it('lets a logged-in person with the action in', async () => {
      const decision = await runGuard(listGuard, (me) => me.flush(person));
      expect(decision).toBe(true);
    });
  });

  describe('requireAction with tryNextRoute', () => {
    const match = requireAction('leasing.party.list', 'tryNextRoute');

    async function runMatch(answer: (request: TestRequest) => void) {
      const result = TestBed.runInInjectionContext(() =>
        match({ path: 'parties' }, [], {} as ActivatedRouteSnapshot),
      );
      const decision = firstValueFrom(asObservable(result));
      answer(http.expectOne('/api/v1/me'));
      return decision;
    }

    it('returns false to try the next route when the action is missing', async () => {
      expect(await runMatch((me) => me.flush(person))).toBe(false);
    });

    it('returns true when the action is allowed', async () => {
      const decision = await runMatch((me) =>
        me.flush({ ...person, allowedActions: ['leasing.party.list'] }),
      );
      expect(decision).toBe(true);
    });

    it('redirects to /login instead of trying the next route without a session', async () => {
      expect(String(await runMatch(notLoggedIn))).toBe('/login');
    });
  });

  describe('property list access', () => {
    const guard = requireAction('leasing.property.list');

    it('allows access when /me includes the list action', async () => {
      const decision = await runGuard(guard, (me) =>
        me.flush({ ...person, allowedActions: ['leasing.property.list'] }),
      );
      expect(decision).toBe(true);
    });

    it('denies access when /me omits the action even for an admin', async () => {
      const decision = await runGuard(guard, (me) => me.flush(person));
      expect(String(decision)).toBe('/');
    });
  });

  describe('room creation', () => {
    const guard = requireAction('leasing.room.create');

    it('allows creation when /me grants leasing.room.create', async () => {
      const decision = await runGuard(guard, (me) =>
        me.flush({ ...person, roles: ['leasing_staff'], allowedActions: ['leasing.room.create'] }),
      );
      expect(decision).toBe(true);
    });

    it('denies creation even for an admin when /me grants only room reads', async () => {
      const decision = await runGuard(guard, (me) =>
        me.flush({ ...person, allowedActions: ['leasing.room.list', 'leasing.room.view'] }),
      );
      expect(String(decision)).toBe('/');
    });
  });

  describe('requireLogin', () => {
    it('sends a person who is not logged in to /login', async () => {
      const decision = await runGuard(requireLogin, notLoggedIn);
      expect(String(decision)).toBe('/login');
    });

    it('lets in a logged-in person without roles', async () => {
      const decision = await runGuard(requireLogin, (me) =>
        me.flush({ ...person, roles: [], allowedActions: [] }),
      );
      expect(decision).toBe(true);
    });
  });
});

function asObservable(result: MaybeAsync<GuardResult>): Observable<GuardResult> {
  if (!isObservable(result)) {
    throw new Error('a guard is expected to return an Observable');
  }
  return result;
}
