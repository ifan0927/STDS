import {
  APIRequestContext,
  Browser,
  expect,
  Locator,
  Page,
  PlaywrightWorkerArgs,
  test as base,
} from '@playwright/test';

import { Me, Role, User, UserDetails, UserList } from '../src/app/api/generated/client/model';

/** Test emails use this domain; the backend allows it (GOOGLE_ALLOWED_DOMAINS). */
export const emailDomain = 'e2e.test';

let emailCount = 0;

/**
 * An email no other test uses: `<prefix>-<timestamp>-<worker>-<n>@e2e.test`.
 * Tests never clean up, so every test creates its own people.
 */
export function uniqueEmail(prefix: string): string {
  emailCount += 1;
  return `${prefix}-${Date.now()}-${test.info().parallelIndex}-${emailCount}@${emailDomain}`;
}

/**
 * Logs `request` in through the test login double (docs/adr/0009); the
 * session cookie lands in its cookie jar. Roles are added to the person's
 * current roles.
 */
export async function testLogin(
  request: APIRequestContext,
  person: { email: string; name: string; roles: Role[] },
): Promise<void> {
  const response = await request.post('/auth/test-login', { data: person });
  expect(response.status(), await response.text()).toBe(204);
}

/** The people API, for setting up what a test does not do on screen. */
export class PeopleApi {
  constructor(private readonly request: APIRequestContext) {}

  async create(details: UserDetails): Promise<User> {
    const response = await this.request.post('/api/v1/users', {
      data: details,
      headers: { 'Idempotency-Key': crypto.randomUUID() },
    });
    expect(response.status(), await response.text()).toBe(201);
    return (await response.json()) as User;
  }

  async assignRoles(id: string, roles: Role[]): Promise<User> {
    const response = await this.request.put(`/api/v1/users/${id}/roles`, { data: { roles } });
    expect(response.status(), await response.text()).toBe(200);
    return (await response.json()) as User;
  }

  /** The person with exactly this email, if any. */
  async find(email: string): Promise<User | undefined> {
    const response = await this.request.get('/api/v1/users', { params: { q: email } });
    expect(response.status(), await response.text()).toBe(200);
    const list = (await response.json()) as UserList;
    return list.items.find((user) => user.email === email);
  }
}

/** The name of the backend's session cookie. */
const sessionCookieName = 'stds_session';

/** The session token a page's browser holds in its session cookie. */
export async function sessionTokenOf(page: Page): Promise<string> {
  const cookie = (await page.context().cookies()).find((c) => c.name === sessionCookieName);
  if (!cookie) {
    throw new Error(`the page has no ${sessionCookieName} cookie`);
  }
  return cookie.value;
}

/**
 * The status of GET /api/v1/me sent with only this session token, as a
 * copy of the cookie kept from before would be sent: it shows whether the
 * server still accepts the session, whatever the browser did with it.
 */
export async function meStatusWithToken(
  playwright: PlaywrightWorkerArgs['playwright'],
  baseURL: string,
  token: string,
): Promise<number> {
  const request = await playwright.request.newContext({
    baseURL,
    storageState: { cookies: [], origins: [] },
  });
  try {
    const response = await request.get('/api/v1/me', {
      headers: { Cookie: `${sessionCookieName}=${token}` },
    });
    return response.status();
  } finally {
    await request.dispose();
  }
}

/** GET /api/v1/me through the page's own session. */
export async function meOf(page: Page): Promise<Me> {
  const response = await page.request.get('/api/v1/me');
  expect(response.status(), await response.text()).toBe(200);
  return (await response.json()) as Me;
}

/** The people list filtered to one email, which shows only that person. */
export function peopleListOf(email: string): string {
  return `/users?q=${encodeURIComponent(email)}`;
}

/** The list row of the person with this email. */
export function rowOf(page: Page, email: string): Locator {
  return page
    .getByRole('row')
    .filter({ has: page.getByRole('cell', { name: email, exact: true }) });
}

/**
 * A separate browser, as another person: its own context, logged in
 * through the test login double. The caller closes its context.
 */
export async function pageAs(
  browser: Browser,
  baseURL: string,
  person: { email: string; name: string; roles: Role[] },
): Promise<Page> {
  const context = await browser.newContext({
    baseURL,
    locale: 'zh-TW',
    timezoneId: 'Asia/Taipei',
    storageState: { cookies: [], origins: [] },
  });
  await testLogin(context.request, person);
  return context.newPage();
}

interface WorkerFixtures {
  /** The worker's administrator, logged in once per worker. */
  adminRequest: APIRequestContext;
  /** The people API as the worker's administrator. */
  people: PeopleApi;
}

interface TestFixtures {
  /** The base URL from the configuration. */
  appURL: string;
}

/**
 * Tests run as the worker's administrator: every page starts with their
 * session cookie. A test that logs out must use its own session (pageAs),
 * or the worker's other tests would lose theirs.
 */
export const test = base.extend<TestFixtures, WorkerFixtures>({
  adminRequest: [
    async ({ playwright }, use, workerInfo) => {
      const baseURL = workerInfo.project.use.baseURL;
      const request = await playwright.request.newContext({ baseURL });
      await testLogin(request, {
        email: `admin-${workerInfo.parallelIndex}@${emailDomain}`,
        name: 'E2E 管理員',
        roles: [Role.admin],
      });
      await use(request);
      await request.dispose();
    },
    { scope: 'worker' },
  ],
  storageState: async ({ adminRequest }, use) => {
    await use(await adminRequest.storageState());
  },
  people: [
    async ({ adminRequest }, use) => {
      await use(new PeopleApi(adminRequest));
    },
    { scope: 'worker' },
  ],
  appURL: async ({ baseURL }, use) => {
    if (!baseURL) {
      throw new Error('baseURL is not configured');
    }
    await use(baseURL);
  },
});

export { expect };
