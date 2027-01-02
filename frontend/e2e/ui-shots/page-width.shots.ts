import type { Page } from '@playwright/test';
import type { Room } from '../../src/app/api/generated/client/model';
import { workbenchPage, adminMe, facilityPage, loggedIn, people, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { leaseData, result as rentPreview, roomId } from './lease-data';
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
  ...{ hasMeter: true, voidedLeases: [], rents: [], facilities: [], note: '' },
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
    'GET /api/v1/workbench-rows': { json: workbenchPage([room]) },
    [`GET /api/v1/rooms/${room.id}`]: { json: room },
  });
  await page.goto(`/workbench?property=${property.id}&room=${room.id}`);
  await expect(page.locator('.ant-descriptions').first()).toBeVisible();
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  // Its panels sit side by side in one grid, which spans the body.
  await checkWidth(page, 1440, 140, 'app-page-frame app-grid');
});

test('a form with its result beside it stacks on narrow screens', async ({ page, api, shot }) => {
  const { room, property, rows } = leaseData('1');
  api({
    ...loggedIn,
    'GET /api/v1/me': { json: { ...adminMe, allowedActions: ['leasing.lease.create'] } },
    [`GET /api/v1/rooms/${roomId}`]: { json: room },
    [`GET /api/v1/properties/${room.propertyId}`]: { json: property },
    'GET /api/v1/workbench-rows': { json: rows },
    [`GET /api/v1/rooms/${roomId}/rent-periods`]: { json: rentPreview(12, 69600) },
  });
  await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
  await page.goto(`/workbench/leases/new?room=${roomId}`);
  await expect(page.locator('app-form-page form')).toBeVisible();
  const right = page.locator('app-grid-item').nth(1);
  const title = right.locator('app-panel .ant-card-head-title');
  await expect(title).toHaveText('各期應繳預覽');
  await expect(title).toBeVisible();
  await expect(right.getByText('$69,600', { exact: true })).toBeVisible();
  await expect(right.getByRole('status')).toHaveCount(0);
  await expect(right.locator('form, button, input, select, textarea, nz-form-control')).toHaveCount(
    0,
  );

  for (const [viewport, width, margin] of [
    [1280, 1032, 24],
    [1920, 1048, 336],
    [900, 652, 24],
  ]) {
    await page.setViewportSize({ width: viewport, height: 720 });
    await checkWidth(page, width, margin, 'app-page-frame app-grid');
    const [form, result] = await page.locator('app-grid-item').evaluateAll((panels) =>
      panels.map((panel) => {
        const { top, bottom, left, right, width } = panel.getBoundingClientRect();
        return { top, bottom, left, right, width };
      }),
    );
    const panel = await page.locator('app-form-page app-panel').boundingBox();
    expect(panel?.width).toBe(Math.min(form.width, 690));
    if (viewport === 900) {
      expect(form.width).toBe(width);
      expect(result.top).toBe(form.bottom + 24);
      expect(result.width).toBe(width);
      continue;
    }
    expect(result.top).toBe(form.top);
    expect(result.left).toBe(form.right + 24);
    expect(form.width).toBeCloseTo(viewport === 1280 ? 680 : 690.67, 0);
    expect(result.width).toBeCloseTo(viewport === 1280 ? 328 : 333, 0);
    if (viewport === 1280) await shot('form-with-result');
  }
});
