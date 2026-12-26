import type { Page } from '@playwright/test';
import type { Room } from '../../src/app/api/generated/client/model';
import { adminMe, facilityPage, loggedIn, people, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: [
        ...adminMe.allowedActions,
        'leasing.property.list',
        'leasing.property.create',
        'leasing.party.list',
        'leasing.party.create',
      ],
    },
  },
  'GET /api/v1/facilities': { json: facilityPage },
  'GET /api/v1/parties': { json: { items: [], page: 1, pageSize: 20, total: 0 } },
};

async function checkWidth(
  page: Page,
  width: number,
  margin: number,
  body = 'app-page-frame app-panel',
) {
  for (const selector of ['app-page-frame > .header', body]) {
    const dimensions = await page.locator(selector).evaluate((element) => {
      const content = document.querySelector('nz-content')!.getBoundingClientRect();
      const box = element.getBoundingClientRect();
      return { width: box.width, left: box.left - content.left, right: content.right - box.right };
    });
    expect(dimensions, selector).toEqual({ width, left: margin, right: margin });
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    page.viewportSize()!.width,
  );
}

// Margins include the shell's 24px padding on each side of the page.
// The first two list widths were measured before introducing the frame limit.
for (const [viewport, listWidth, listMargin, formMargin] of [
  [1280, 1032, 24, 195],
  [1440, 1192, 24, 275],
  [1920, 1200, 260, 515],
]) {
  test(`property list width at ${viewport}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width: viewport, height: 720 });
    api({
      ...session,
      'GET /api/v1/properties': {
        json: { items: properties.slice(0, 20), page: 1, pageSize: 20, total: properties.length },
      },
    });
    await page.goto('/properties');
    await expect(page.locator('td').first()).toBeVisible();
    await checkWidth(page, listWidth, listMargin);
    await shot(`property-list-width-${viewport}`);
  });

  for (const resource of ['facilities', 'users', 'parties', 'properties']) {
    test(`${resource} form width at ${viewport}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width: viewport, height: 720 });
      api(session);
      await page.goto(`/${resource}/new`);
      await expect(page.locator('app-form-page form')).toBeVisible();
      await checkWidth(page, 690, formMargin);
      await shot(`${resource}-form-width-${viewport}`);
    });
  }
}

const states: readonly [string, ApiReply, string][] = [
  ['loading', 'pending', 'nz-spin'],
  ['error', problem(500, '無法載入人員。', 'internal'), 'nz-alert'],
  ['forbidden', problem(403, '沒有權限', 'forbidden'), '.ant-result-403'],
];

for (const [state, reply, selector] of states) {
  test(`user form keeps its width when ${state}`, async ({ page, api, shot }) => {
    const path = `/users/${people[1].id}`;
    api({ ...loggedIn, [`GET /api/v1${path}`]: reply });
    await page.goto(`${path}/edit`);
    await expect(page.locator(`app-view-state ${selector}`)).toBeVisible();
    await checkWidth(page, 690, 195);
    await shot(`user-form-width-${state}`);
  });
}

test('a narrow form fills the available space', async ({ page, api }) => {
  await page.setViewportSize({ width: 900, height: 720 });
  api(loggedIn);
  await page.goto('/users/new');
  await expect(page.locator('app-form-page form')).toBeVisible();
  await checkWidth(page, 652, 24);
});

const property = properties[0];
const room: Room = {
  ...{ id: '0193f0b0-0000-7000-8000-000000000001', propertyId: property.id },
  ...{ propertyDisplayName: property.displayName, number: '305', type: 'suite', floor: '3 樓' },
  ...{ areaHundredths: 825, status: 'rentable', allowedActions: [], blockedActions: [] },
  ...{ rents: [], facilities: [], note: '' },
};

test('the workbench centres its header and panel together', async ({ page, api }) => {
  await page.setViewportSize({ width: 1920, height: 720 });
  api({
    ...loggedIn,
    'GET /api/v1/me': {
      json: {
        ...adminMe,
        allowedActions: [...adminMe.allowedActions, 'leasing.property.list', 'leasing.room.list'],
      },
    },
    'GET /api/v1/properties': { json: { items: [property], page: 1, pageSize: 100, total: 1 } },
    'GET /api/v1/rooms': { json: { items: [room], page: 1, pageSize: 100, total: 1 } },
    [`GET /api/v1/rooms/${room.id}`]: { json: room },
  });
  await page.addInitScript(() => Object.assign(window, { useRoomApiFixtures: true }));
  await page.goto(`/workbench?property=${property.id}&room=${room.id}`);
  await expect(page.locator('.ant-descriptions').first()).toBeVisible();
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  // Its panels sit side by side in one grid, which spans the body.
  await checkWidth(page, 1440, 140, 'app-page-frame app-grid');
});
