import { loggedIn } from './fixtures';
import { expect, test } from './harness';

test('mixed selectable rows centre two contiguous lines', async ({ page, api, shot }) => {
  api(loggedIn);
  await page.goto('/ui-shots/selectable-list');
  const rows = page.getByRole('option');
  await expect(rows).toHaveCount(6);
  await expect(rows.nth(2)).toHaveAttribute('aria-selected', 'true');
  await expect(rows.nth(2)).toHaveAccessibleName('F307 吳心怡 和安大樓 租金 $17,250 逾期 52 天');
  await page.evaluate(() => document.fonts.ready);

  const layout = await rows.evaluateAll((options) =>
    options.map((row) => {
      const box = row.getBoundingClientRect();
      const first = row.querySelector('span')!.getBoundingClientRect();
      const secondary = row.querySelector<HTMLElement>('.secondary');
      const second = secondary?.getBoundingClientRect();
      const tag = row.querySelector('nz-tag')?.getBoundingClientRect();
      return {
        height: box.height,
        firstHeight: first.height,
        secondHeight: second?.height,
        top: first.top - box.top,
        bottom: box.bottom - (second ?? first).bottom,
        gap: second && second.top - first.bottom,
        tagOnFirstLine: tag && tag.top >= first.top && tag.bottom <= first.bottom,
        fullWidth: second && second.left === first.left && second.right === box.right - 8,
        clipped: secondary && secondary.scrollWidth > secondary.clientWidth,
      };
    }),
  );
  expect(layout.map((row) => row.height)).toEqual([36, 54, 54, 54, 36, 54]);
  for (const index of [1, 2, 3, 5]) {
    const row = layout[index];
    expect(row.firstHeight).toBe(22);
    expect(row.secondHeight).toBe(22);
    expect(row.top).toBe(5);
    expect(row.bottom).toBe(5);
    expect(row.gap).toBe(0);
    expect(row.gap).toBeLessThan(row.top + layout[index - 1].bottom);
    expect(row.fullWidth).toBe(true);
  }
  expect(layout[2].tagOnFirstLine).toBe(true);
  expect(layout[3].clipped).toBe(true);
  await shot('selectable-list-mixed');
});
