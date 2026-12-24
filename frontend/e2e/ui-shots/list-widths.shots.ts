import type { Page } from '@playwright/test';
import { facilityPage, loggedIn, peoplePage } from './fixtures';
import { expect, test } from './harness';

for (const { path, data, width, columns } of [
  { path: 'users', data: peoplePage, width: 1280, columns: [176, 198, 96, 176, 160, 176] },
  { path: 'facilities', data: facilityPage, width: 1280, columns: [320, 160, 96, 406] },
  { path: 'facilities', data: facilityPage, width: 1440, columns: [320, 160, 96, 566] },
]) {
  test(`${path} column widths at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api({ ...loggedIn, [`GET /api/v1/${path}`]: { json: data } });
    await page.goto('/' + path);
    await expect(page.locator('tbody td').first()).toBeVisible();
    await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);

    const headers = page.locator('thead th');
    expect(await headers.evaluateAll((cells) => cells.map((cell) => cell.clientWidth))).toEqual(
      columns,
    );
    await expectNoOverflow(page);
    if (width === 1440) {
      await shot('facility-list-ready-1440');
    }
  });
}

async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(() =>
    [document.documentElement, ...document.querySelectorAll('body, body *')]
      .filter(
        (el) =>
          el === document.documentElement || /auto|scroll/.test(getComputedStyle(el).overflowX),
      )
      .filter((el) => el.scrollWidth > el.clientWidth)
      .map((el) => el.tagName + '.' + el.className),
  );
  expect(overflow).toEqual([]);
}

async function expectWidths(page: Page, expected: number[]) {
  const headers = page.locator('thead th');
  await expect
    .poll(() => headers.evaluateAll((cells) => cells.map((cell) => cell.clientWidth)))
    .toEqual(expected);
  await expectNoOverflow(page);
}

async function drag(page: Page, index: number, delta: number, expected: number[]) {
  const header = page.locator('thead th').nth(index);
  const { x, y } = await header.evaluate((cell) => {
    const rect = cell.getBoundingClientRect();
    return { x: rect.right - 1, y: rect.top + rect.height / 2 };
  });
  await page.mouse.move(x, y);
  await expect(header.locator('nz-resize-handle')).toHaveCSS('cursor', 'ew-resize');
  await page.mouse.down();
  await page.mouse.move(x + delta + 1, y, { steps: 5 });
  await expectWidths(page, expected);
  await page.mouse.up();
  await expectWidths(page, expected);
}

test('users resize against email then the right neighbour and reset when available width changes', async ({
  page,
  api,
}) => {
  api({ ...loggedIn, 'GET /api/v1/users': { json: peoplePage } });
  await page.goto('/users');
  await expect(page.locator('tbody td').first()).toBeVisible();
  await expect(page.locator('thead nz-resize-handle')).toHaveCount(5);
  await expect(page.locator('thead th').last().locator('nz-resize-handle')).toHaveCount(0);
  await drag(page, 0, 150, [302, 72, 96, 176, 160, 176]);
  await drag(page, 2, 40, [302, 72, 136, 136, 160, 176]);
  await drag(page, 2, -90, [302, 72, 72, 200, 160, 176]);
  await page.getByRole('button', { name: '收合選單' }).click();
  await expectWidths(page, [176, 318, 96, 176, 160, 176]);
  await drag(page, 0, 60, [236, 258, 96, 176, 160, 176]);
  await page.getByRole('button', { name: '展開選單' }).click();
  await expectWidths(page, [176, 198, 96, 176, 160, 176]);
  await drag(page, 0, 60, [236, 138, 96, 176, 160, 176]);
  await page.setViewportSize({ width: 1440, height: 720 });
  await expectWidths(page, [176, 358, 96, 176, 160, 176]);
});

test('facilities resize against actions without sorting and still sort by title', async ({
  page,
  api,
  shot,
}) => {
  const name = '地下停車場出入口車牌辨識及自動門禁管理系統';
  const items = facilityPage.items.map((item, i) => (i === 0 ? { ...item, name } : item));
  api({ ...loggedIn, 'GET /api/v1/facilities': { json: { ...facilityPage, items } } });
  await page.goto('/facilities');
  const cell = page.locator('tbody td').first();
  await expect(cell).toHaveText(name);
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
  const before = page.url();
  await drag(page, 0, -200, [120, 160, 96, 606]);
  await expect(page).toHaveURL(before);
  await expect(cell).toHaveAttribute('title', name);
  await expect(cell).toHaveCSS('text-overflow', 'ellipsis');
  expect(await cell.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
  await drag(page, 0, 550, [606, 160, 96, 120]);
  expect(await cell.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await expect(page).toHaveURL(before);
  await page.mouse.move(0, 0);
  await shot('facility-list-name-widened');
  await page.locator('thead th').first().click();
  await expect(page).not.toHaveURL(before);
  await expectWidths(page, [606, 160, 96, 120]);
  await expect(cell).toHaveText(name);

  api({
    ...loggedIn,
    'GET /api/v1/facilities': { json: { ...facilityPage, items: [], total: 0 } },
  });
  const search = page.getByLabel('搜尋名稱');
  await search.fill('查無此設施');
  await search.press('Enter');
  await expect(page.getByText('沒有符合條件的設施')).toBeVisible();
  api({ ...loggedIn, 'GET /api/v1/facilities': { json: facilityPage } });
  await page.getByRole('button', { name: '清除' }).click();
  await expect(cell).toHaveText('冷氣');
  await expectWidths(page, [606, 160, 96, 120]);

  await page.reload();
  await expectWidths(page, [320, 160, 96, 406]);
});
