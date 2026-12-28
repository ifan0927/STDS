import { test as base, type Route } from '@playwright/test';

// Answers every request of the page, so screens render without a backend:
// the app's files from the build, the backend's paths from fixed data. A
// request nothing answers fails the test instead of leaving a broken screen.
//
// The project has no Node type definitions (@types/node), so files are
// served with route.fulfill({ path }) instead of node:fs.

/** The build `ng build` writes, relative to this project's directory. */
const DIST = 'dist/stds/browser';
/** Paths the backend answers: the API (generated client, /api/v1) and the login flow. */
const BACKEND_PREFIXES = ['/api/', '/auth/'];
/** Where the screenshots go, relative to this project's directory. */
const SHOTS = 'ui-shots/latest';

/** 'pending' never answers, for the loading state. */
export type ApiReply = { status?: number; contentType?: string; json: unknown } | 'pending';
/** Keys are "METHOD path" without the query string, e.g. "GET /api/v1/users". */
export type ApiMap = Readonly<Record<string, ApiReply>>;

/** The directory of the configuration file, i.e. the frontend project. */
function projectDir(): string {
  const configFile = base.info().config.configFile;
  if (!configFile) {
    throw new Error('ui-shots: run with -c playwright.ui-shots.config.ts');
  }
  return configFile.slice(0, configFile.lastIndexOf('/'));
}

/** A request path as a file of the build, or null when it cannot name one. */
function distFile(dist: string, pathname: string): string | null {
  let decoded: string;
  try {
    decoded = decodeURIComponent(pathname);
  } catch {
    return null;
  }
  // URL parsing already removed plain dot segments; these are encoded ones.
  if (decoded.split('/').includes('..') || decoded.includes('\0') || decoded.includes('\\')) {
    return null;
  }
  return dist + decoded;
}

function hasExtension(pathname: string): boolean {
  return /\.[a-z0-9]+$/i.test(pathname.slice(pathname.lastIndexOf('/') + 1));
}

async function serveDist(
  route: Route,
  dist: string,
  pathname: string,
  problems: string[],
): Promise<void> {
  // Addresses without an extension are the app's routes (SPA fallback).
  if (!hasExtension(pathname)) {
    try {
      await route.fulfill({ path: `${dist}/index.html` });
    } catch {
      // Fails clearly when the build is missing, not as a blank page.
      problems.push(`no build at ${dist}: run ng build --configuration development`);
      await route.abort();
    }
    return;
  }
  const file = distFile(dist, pathname);
  try {
    if (!file) throw new Error('bad path');
    await route.fulfill({ path: file });
  } catch {
    await route.fulfill({ status: 404, body: '' });
  }
}

interface Fixtures {
  roomFixtures: boolean;
  /** Sets the backend's answers; call before page.goto. */
  api: (map: ApiMap) => void;
  /** Waits for the fonts, then saves `ui-shots/latest/<name>.png`. */
  shot: (name: string, options?: { fullPage?: boolean }) => Promise<void>;
}

export const test = base.extend<Fixtures>({
  roomFixtures: [true, { option: true }],
  api: async ({ page, baseURL, roomFixtures }, use) => {
    const problems: string[] = [];
    if (roomFixtures) await page.addInitScript(() => sessionStorage.setItem('roomFixtures', '1'));
    let map: ApiMap = {};
    const dist = `${projectDir()}/${DIST}`;
    page.on('pageerror', (error) => problems.push(`pageerror: ${error.message}`));

    await page.route('**/*', async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (url.origin !== baseURL) {
        problems.push(`external request: ${url.origin}${url.pathname}`);
        await route.abort();
        return;
      }
      if (!BACKEND_PREFIXES.some((prefix) => url.pathname.startsWith(prefix))) {
        await serveDist(route, dist, url.pathname, problems);
        return;
      }
      const key = `${request.method()} ${url.pathname}`;
      const reply = map[key];
      if (reply === undefined) {
        problems.push(`no fixture: ${key}`);
        await route.abort();
        return;
      }
      if (reply === 'pending') return;
      await route.fulfill({
        status: reply.status ?? 200,
        contentType: reply.contentType ?? 'application/json',
        body: JSON.stringify(reply.json),
      });
    });

    await use((next) => {
      map = next;
    });
    if (problems.length > 0) throw new Error(problems.join('\n'));
  },

  shot: async ({ page }, use) => {
    const dir = `${projectDir()}/${SHOTS}`;
    await use(async (name, options = {}) => {
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({
        path: `${dir}/${name}.png`,
        animations: 'disabled',
        fullPage: options.fullPage ?? false,
      });
    });
  },
});

export { expect } from '@playwright/test';
