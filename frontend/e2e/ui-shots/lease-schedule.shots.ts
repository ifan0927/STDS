import { adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: [
    ...adminMe.allowedActions,
    'leasing.property.list',
    'leasing.room.list',
    'leasing.room.view',
  ],
};

for (const width of [1280, 1920]) {
  for (const [room, periods] of [
    ['A05', 12],
    ['A02', 240],
    ['A01', 0],
  ] as const) {
    test(`lease ${room} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api({ ...loggedIn, ...tabReplies, 'GET /api/v1/me': { json: me } });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: room }).click();
      const table = page.locator('app-lease-data app-panel-table');
      if (periods) {
        await page.getByRole('button', { name: '顯示各期明細' }).click();
        await expect(table.locator('tbody tr')).toHaveCount(periods);
        await table.evaluate((el) => el.scrollIntoView({ block: 'center' }));
        if (periods === 240) {
          const header = table.locator('thead tr');
          const top = await header.evaluate((el) => el.getBoundingClientRect().top);
          await table.evaluate((el) => (el.scrollTop = el.scrollHeight));
          await expect(table.locator('tbody tr').last()).toBeInViewport();
          expect(await header.evaluate((el) => el.getBoundingClientRect().top)).toBe(top);
        }
      } else {
        await expect(table.locator('tbody tr')).toHaveCount(2);
        await table.evaluate((el) => el.scrollIntoView({ block: 'end' }));
        if (width === 1280) {
          const fits = await table.evaluate((el) => {
            const panel = el
              .closest('app-panel')!
              .querySelector('.ant-card-body')!
              .getBoundingClientRect();
            const inside = (cell: Element) => {
              const box = cell.getBoundingClientRect();
              return box.left >= panel.left + 24 && box.right <= panel.right - 24 && box.width > 0;
            };
            return {
              columns: [...el.querySelectorAll('th')].map(inside),
              cells: [...el.querySelectorAll('td, button')].every(inside),
              overflow: el.scrollWidth - el.clientWidth,
            };
          });
          expect(fits).toEqual({ columns: [true, true, true, true], cells: true, overflow: 0 });
        }
      }
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`lease-${periods || 'others'}-${width}`);
    });
  }
}
