import type { Page } from '@playwright/test';
import { expect, test } from './harness';

async function measure(page: Page) {
  return page.locator('app-panel-table').evaluate((table) => {
    const header = table.querySelector('thead tr')!;
    const cells = (row: Element) =>
      Array.from(row.children, (cell) => {
        const range = document.createRange();
        range.selectNodeContents(cell.tagName === 'TH' ? cell.firstChild! : cell);
        const text = range.getBoundingClientRect();
        const box = cell.getBoundingClientRect();
        return {
          left: text.left,
          right: text.right,
          fits: text.left >= box.left && text.right <= box.right,
        };
      });
    const labels = cells(header);
    const rows = Array.from(table.querySelectorAll('tbody tr'))
      .filter((row) => row.children.length === 3)
      .map(cells);
    return {
      count: rows.length,
      separated: [labels, ...rows].every((row) =>
        row.every((cell, i) => cell.fits && (!i || row[i - 1].right < cell.left)),
      ),
      aligned: rows.every((row) =>
        [1, 2].every((i) => Math.abs(labels[i].right - row[i].right) < 1),
      ),
      top: header.getBoundingClientRect().top,
      scroll: table.scrollTop,
      height: document.documentElement.scrollHeight,
      overflow: table.scrollWidth - table.clientWidth,
    };
  });
}

for (const width of [1280, 1920]) {
  for (const state of ['normal', 'long']) {
    test(`rent comparison ${state} at ${width}`, async ({ page, api, shot }) => {
      api({});
      await page.setViewportSize({ width, height: 900 });
      await page.goto(`/rent-comparison-shot?${state}`);
      await expect(page.getByText('變更後合計')).toBeVisible();
      if (state === 'normal') {
        await expect(page.locator('tbody td:first-child').last()).toContainText(
          '原手動調整為 $2,000，不保留',
        );
      }
      await page.evaluate(() => document.fonts.ready);
      const before = await measure(page);
      expect(before).toMatchObject({
        count: state === 'normal' ? 2 : 60,
        separated: true,
        aligned: true,
        overflow: 0,
      });
      expect(before.height).toBe(900);
      await shot(`rent-comparison-${state}-${width}`);
      if (state === 'long') {
        await page
          .locator('app-panel-table')
          .evaluate((table) => (table.scrollTop = table.scrollHeight));
        const after = await measure(page);
        expect(after.scroll).toBeGreaterThan(0);
        expect(after).toEqual({ ...before, scroll: after.scroll });
        await expect(page.getByText(/2030-12-01/)).toBeInViewport();
        await shot(`rent-comparison-scrolled-${width}`);
      }
    });
  }
}

for (const [state, selector] of [
  ['empty', 'text=填妥後顯示'],
  ['loading', '[role=status]'],
  ['error', 'nz-alert'],
]) {
  test(`rent comparison ${state}`, async ({ page, api, shot }) => {
    api({});
    await page.goto(`/rent-comparison-shot?${state}`);
    await expect(page.locator(selector)).toBeVisible();
    await shot(`rent-comparison-${state}`);
  });
}
