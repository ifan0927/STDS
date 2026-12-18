import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import type { Me } from './api/generated/client/model';
import { routes } from './app.routes';

const amy: Me = {
  userId: 'u1',
  email: 'amy@example.com',
  displayName: 'Amy',
  roles: ['admin'],
  allowedActions: ['platform.user.list'],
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

  it('is 待開通 when the backend does not allow the people list', async () => {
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
