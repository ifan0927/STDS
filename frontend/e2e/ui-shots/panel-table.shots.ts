import { loggedIn } from './fixtures';
import { expect, test } from './harness';

for (const [state, waitFor] of [
  ['ready', 'td:has-text("王小明")'],
  ['empty', 'text=尚無人員'],
  ['loading', '.ant-spin-spinning'],
  ['error', '.ant-alert-error'],
]) {
  test(`panel table ${state}`, async ({ page, api, shot }) => {
    api(loggedIn);
    await page.goto(`/ui-shots/panel-table/${state}`);
    await expect(page.locator(waitFor)).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`panel-table-${state}`);
  });
}

test('panel table keeps the header aligned while scrolling 240 rows', async ({
  page,
  api,
  shot,
}) => {
  api(loggedIn);
  const body = page.locator('.ant-table-body');
  const rows = body.locator('tr.ant-table-row');
  const header = page.locator('.ant-table-header');
  for (const width of [1280, 1920]) {
    await page.setViewportSize({ width, height: 720 });
    await page.goto('/ui-shots/panel-table/ready');
    await expect(rows.first()).toBeVisible();
    const short = await body.evaluate((el) => ({
      height: el.clientHeight,
      content: el.scrollHeight,
      rows: el.querySelector('tbody')!.getBoundingClientRect().height,
    }));
    expect(short.height).toBeLessThan(480);
    expect(short.height).toBe(short.content);
    expect(short.height).toBe(short.rows);

    await page.goto('/ui-shots/panel-table/twelve');
    await expect(rows).toHaveCount(12);
    const height = await page.evaluate(() => document.documentElement.scrollHeight);

    await page.goto('/ui-shots/panel-table/long');
    await expect(rows).toHaveCount(240);
    await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    const top = await header.evaluate((el) => el.getBoundingClientRect().top);
    const scroll = await body.evaluate((el) => {
      el.scrollTop = (el.scrollHeight - el.clientHeight) / 2;
      return { height: el.clientHeight, offset: el.scrollTop };
    });
    expect(scroll.height).toBe(480);
    expect(scroll.offset).toBeGreaterThan(0);
    await expect(rows.nth(119)).toBeInViewport();
    expect(await header.evaluate((el) => el.getBoundingClientRect().top)).toBe(top);

    const size = await page.evaluate(() => ({
      height: document.documentElement.scrollHeight,
      width: document.documentElement.scrollWidth,
    }));
    const widths = (cells: Element[]) => cells.map((cell) => cell.getBoundingClientRect().width);
    const columns = header.locator('th:not(.ant-table-cell-scrollbar)');
    const middle = rows.nth(119).locator('td');
    const headings = await columns.evaluateAll(widths);
    const cells = await middle.evaluateAll(widths);
    console.log({ width, short, height, scroll, size, headings, cells });
    expect(size).toEqual({ height, width });
    expect(headings).toHaveLength(5);
    expect(cells).toHaveLength(headings.length);
    cells.forEach((cell, i) => expect(Math.abs(cell - headings[i])).toBeLessThanOrEqual(1));
    const available = await body.evaluate((el) => el.clientWidth);
    const expected = [320, available - 320 - 96 - 96 - 176, 96, 96, 176];
    expected.forEach((value, i) => {
      expect(Math.abs(headings[i] - value)).toBeLessThanOrEqual(1);
      expect(Math.abs(cells[i] - value)).toBeLessThanOrEqual(1);
    });
    if (width === 1280) await shot('panel-table-long');

    const { right, y } = await columns.first().evaluate((cell) => {
      const rect = cell.getBoundingClientRect();
      return { right: rect.right, y: rect.top + rect.height / 2 };
    });
    await page.mouse.move(right - 1, y);
    await page.mouse.down();
    await page.mouse.move(right + 40, y, { steps: 5 });
    await page.mouse.up();
    const resized = [360, expected[1] - 40, 96, 96, 176];
    await expect.poll(() => columns.evaluateAll(widths)).toEqual(resized);
    await expect.poll(() => middle.evaluateAll(widths)).toEqual(resized);
  }
});
