import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import {
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';

import type { Me } from './api/generated/client/model';
import { routes } from './app.routes';

const amy: Me = {
  userId: 'u1',
  email: 'amy@example.com',
  displayName: 'Amy',
  roles: ['admin'],
  allowedActions: ['platform.user.list'],
};

const leasingStaff: Me = {
  ...amy,
  roles: ['leasing_staff'],
  allowedActions: ['leasing.facility.list'],
};
const adminWithBothLists: Me = {
  ...amy,
  allowedActions: ['platform.user.list', 'leasing.facility.list'],
};

describe('the first screen', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
  });

  // Opens / and answers /me with `answer`; returns where the browser ends up.
  async function openHome(answer: (me: TestRequest) => void): Promise<string> {
    const harness = await RouterTestingHarness.create();
    const navigation = harness.navigateByUrl('/');
    const http = TestBed.inject(HttpTestingController);
    // The router asks for /me a few ticks after the navigation starts.
    answer(await vi.waitFor(() => http.expectOne('/api/v1/me')));
    await navigation;
    return TestBed.inject(Router).url;
  }

  it('is the people list when the backend allows it', async () => {
    const url = await openHome((me) => me.flush(amy));
    expect(url).toBe('/users');
  });

  it('is the facility list for leasing staff with only that action', async () => {
    const url = await openHome((me) => me.flush(leasingStaff));
    expect(url).toBe('/facilities');
  });

  it('prefers the people list for an administrator with both list actions', async () => {
    const url = await openHome((me) => me.flush(adminWithBothLists));
    expect(url).toBe('/users');
  });

  it('is 待開通 when the backend allows neither list', async () => {
    const url = await openHome((me) =>
      me.flush({ ...amy, roles: ['leasing_staff'], allowedActions: [] }),
    );
    expect(url).toBe('/pending');
  });

  it('is the login page without a session', async () => {
    const url = await openHome((me) => me.flush(null, { status: 401, statusText: 'Unauthorized' }));
    expect(url).toBe('/login');
  });
});

describe('the login page', () => {
  // A 401 loads /login as a full page; an API call here could 401 again and loop.
  it('calls no API', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/login');
    expect(TestBed.inject(Router).url).toBe('/login');
    TestBed.inject(HttpTestingController).expectNone((request) => request.url.startsWith('/api/'));
  });
});

describe('the routing table', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
  });

  const person = { userId: 'u1', email: 'amy@example.com', displayName: 'Amy' };
  // `null` answers /me with 401. "list only" matches no role today; it shows
  // that each screen checks its own action, not just the list's.
  const people: Record<string, Me | null> = {
    'logged out': null,
    'no roles': { ...person, roles: [], allowedActions: [] },
    'staff only': { ...person, roles: ['leasing_staff'], allowedActions: [] },
    admin: {
      ...person,
      roles: ['admin'],
      allowedActions: ['platform.user.list', 'platform.user.create', 'platform.user.view'],
    },
    'list only': { ...person, roles: ['scrivener_staff'], allowedActions: ['platform.user.list'] },
    'scrivener staff': { ...person, roles: ['scrivener_staff'], allowedActions: [] },
    'leasing staff': leasingStaff,
    'admin with both lists': adminWithBothLists,
  };

  it('denies property creation in place with both list grants', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideNzIcons([HomeOutline, LogoutOutline, MenuFoldOutline, TeamOutline, UserOutline]),
      ],
    });
    const harness = await RouterTestingHarness.create();
    const url = '/properties/new';
    const navigation = harness.navigateByUrl(url);
    const http = TestBed.inject(HttpTestingController);
    const me = await vi.waitFor(() => http.expectOne('/api/v1/me'));
    me.flush({
      ...leasingStaff,
      allowedActions: ['leasing.party.list', 'leasing.property.list'],
    });
    await navigation;
    await harness.fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe(url);
    const root = harness.routeNativeElement!;
    expect(root.querySelector('.ant-result-403')?.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.querySelector('app-property-form')).toBeNull();
  });

  it('opens facilities with just the facility list action', async () => {
    const harness = await RouterTestingHarness.create();
    const navigation = harness.navigateByUrl('/facilities');
    const http = TestBed.inject(HttpTestingController);
    const me = await vi.waitFor(() => http.expectOne('/api/v1/me'));
    me.flush({ ...person, roles: ['leasing_staff'], allowedActions: ['leasing.facility.list'] });
    await navigation;
    expect(TestBed.inject(Router).url).toBe('/facilities');
  });

  it.each([
    ['leasing.facility.list', '/facilities'],
    ['leasing.facility.create', '/facilities/new'],
  ])('guards facility creation with %s', async (action, destination) => {
    const harness = await RouterTestingHarness.create();
    const navigation = harness.navigateByUrl('/facilities/new');
    const http = TestBed.inject(HttpTestingController);
    const me = await vi.waitFor(() => http.expectOne('/api/v1/me'));
    me.flush({ ...person, roles: ['leasing_staff'], allowedActions: [action] });
    await navigation;
    expect(TestBed.inject(Router).url).toBe(destination);
  });

  // Where each person lands, in the order of `people`.
  // prettier-ignore
  const table: [string, ...string[]][] = [
    // address          logged out  no roles    staff only  admin              list only   scrivener   leasing        admin with both lists
    ['/',               '/login',   '/pending', '/pending', '/users',          '/users',   '/pending', '/facilities', '/users'],
    ['/pending',        '/login',   '/pending', '/pending', '/pending',        '/pending', '/pending', '/pending',    '/pending'],
    ['/facilities',     '/login',   '/pending', '/pending', '/users',          '/users',   '/pending', '/facilities', '/facilities'],
    ['/users',          '/login',   '/pending', '/pending', '/users',          '/users',   '/pending', '/facilities', '/users'],
    ['/users/new',      '/login',   '/pending', '/pending', '/users/new',      '/users',   '/pending', '/facilities', '/users'],
    ['/users/u2/edit',  '/login',   '/pending', '/pending', '/users/u2/edit',  '/users',   '/pending', '/facilities', '/users'],
    // Unknown addresses, e.g. the removed roles page: wherever / sends.
    ['/users/u2/roles', '/login',   '/pending', '/pending', '/users',          '/users',   '/pending', '/facilities', '/users'],
    ['/nowhere',        '/login',   '/pending', '/pending', '/users',          '/users',   '/pending', '/facilities', '/users'],
  ];

  for (const [address, ...landings] of table) {
    Object.entries(people).forEach(([who, me], column) => {
      it(`sends ${who} opening ${address} to ${landings[column]}`, async () => {
        const harness = await RouterTestingHarness.create();
        const navigation = harness.navigateByUrl(address);
        const http = TestBed.inject(HttpTestingController);
        // Only the first guard asks; later checks reuse the answer.
        const request = await vi.waitFor(() => http.expectOne('/api/v1/me'));
        if (me) {
          request.flush(me);
        } else {
          request.flush(null, { status: 401, statusText: 'Unauthorized' });
        }
        await navigation;
        expect(TestBed.inject(Router).url).toBe(landings[column]);
      });
    });
  }
});
