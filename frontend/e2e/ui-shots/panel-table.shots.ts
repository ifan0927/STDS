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

const visibleScrollbars = test.extend({
  launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] },
});

for (const visible of [false, true]) {
  const run = visible ? visibleScrollbars : test;
  const title = visible
    ? 'panel table keeps 240 rows aligned after narrowing with visible scrollbars'
    : 'panel table keeps the header aligned while scrolling 240 rows';

  run(title, async ({ page, api, shot }) => {
    api(loggedIn);
    const panel = page.locator('app-panel-table');
    const rows = panel.locator('tbody tr');
    const header = panel.locator('thead tr');
    const columns = header.locator('th');
    const middle = rows.nth(119).locator('td');
    const widths = (cells: Element[]) => cells.map((cell) => cell.getBoundingClientRect().width);

    for (const width of visible ? [1600] : [1280, 1920]) {
      await page.setViewportSize({ width, height: 720 });
      await page.goto('/ui-shots/panel-table/ready');
      await expect(rows.first()).toBeVisible();
      const short = await panel.evaluate((el) => ({
        height: el.clientHeight,
        content: el.scrollHeight,
        table: el.querySelector('table')!.getBoundingClientRect().height,
        scrollbar: el.getBoundingClientRect().width - el.clientWidth,
      }));
      expect(short.height).toBeLessThan(535);
      expect(short.height).toBe(short.content);
      expect(short.height).toBe(short.table);
      expect(short.scrollbar).toBe(0);

      await page.goto('/ui-shots/panel-table/twelve');
      await expect(rows).toHaveCount(12);
      const height = await page.evaluate(() => document.documentElement.scrollHeight);

      await page.goto('/ui-shots/panel-table/long');
      await expect(rows).toHaveCount(240);
      await expect(panel.locator('table')).toHaveCount(1);
      await expect(page.locator('nz-spin > div')).toHaveClass(['ant-spin-container']);
      const top = await header.evaluate((el) => el.getBoundingClientRect().top);
      const offset = await panel.evaluate((el) => {
        el.scrollTop = (el.scrollHeight - el.clientHeight) / 2;
        return el.scrollTop;
      });
      expect(offset).toBeGreaterThan(0);
      const size = await page.evaluate(() => ({
        height: document.documentElement.scrollHeight,
        width: document.documentElement.scrollWidth,
        available: document.documentElement.clientWidth,
      }));
      console.log({ width, short, height, top, offset, size });
      expect(size.height).toBe(height);
      expect(size.width).toBe(size.available);
      if (!visible) expect(size.width).toBe(width);

      const checkLayout = async (nameWidth: number) => {
        await expect(rows.nth(119)).toBeInViewport();
        expect(await header.evaluate((el) => el.getBoundingClientRect().top)).toBe(top);
        const uncovered = await columns.evaluateAll((cells) =>
          cells.every((cell) => {
            const rect = cell.getBoundingClientRect();
            return cell.contains(
              document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
            );
          }),
        );
        expect(uncovered).toBe(true);
        const box = await panel.evaluate((el) => ({
          height: el.clientHeight,
          width: el.clientWidth,
          content: el.scrollWidth,
          scrollbar: el.getBoundingClientRect().width - el.clientWidth,
          scroll: el.scrollTop,
        }));
        expect(box.height).toBe(535);
        expect(box.scroll).toBe(offset);
        expect(box.content).toBe(box.width);
        if (visible) expect(box.scrollbar).toBeGreaterThan(0);
        const headings = await columns.evaluateAll(widths);
        const cells = await middle.evaluateAll(widths);
        console.log({ box, headings, cells });
        const expected = [nameWidth, box.width - nameWidth - 96 - 96 - 176, 96, 96, 176];
        expect(headings).toHaveLength(expected.length);
        expect(cells).toHaveLength(expected.length);
        expected.forEach((value, i) => {
          expect(Math.abs(headings[i] - cells[i])).toBeLessThanOrEqual(1);
          expect(Math.abs(headings[i] - value)).toBeLessThanOrEqual(1);
          expect(Math.abs(cells[i] - value)).toBeLessThanOrEqual(1);
        });
        return expected;
      };

      await checkLayout(320);
      if (width === 1280) await shot('panel-table-long');
      if (visible) {
        await page.setViewportSize({ width: 1280, height: 720 });
        await checkLayout(320);
      }

      const { right, y } = await columns.first().evaluate((cell) => {
        const rect = cell.getBoundingClientRect();
        return { right: rect.right, y: rect.top + rect.height / 2 };
      });
      await page.mouse.move(right - 1, y);
      await page.mouse.down();
      await page.mouse.move(right + 40, y, { steps: 5 });
      await page.mouse.up();
      await expect.poll(() => columns.first().evaluate((cell) => cell.clientWidth)).toBe(360);
      const resized = await checkLayout(360);
      await expect.poll(() => columns.evaluateAll(widths)).toEqual(resized);
      await expect.poll(() => middle.evaluateAll(widths)).toEqual(resized);
    }
  });
}
