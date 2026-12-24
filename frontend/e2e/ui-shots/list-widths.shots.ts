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
    if (width === 1440) {
      await shot('facility-list-ready-1440');
    }
  });
}
