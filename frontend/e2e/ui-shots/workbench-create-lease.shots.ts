import { adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: [
    'leasing.property.list',
    'leasing.room.list',
    'leasing.room.view',
    'leasing.lease.create',
  ],
};

for (const width of [1280, 1920]) {
  for (const [state, number, ready] of [
    ['vacant', 'A10', '啟用中'],
    ['occupied', 'A05', '$11,600（已收 $11,600）'],
  ]) {
    test(`create lease from ${state} room at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api({ ...loggedIn, ...tabReplies, 'GET /api/v1/me': { json: me } });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: number }).click();
      await expect(page.locator('app-grid-item').last().getByText(ready).first()).toBeVisible();
      if (state === 'occupied') await page.getByRole('button', { name: '租約操作' }).click();
      await expect(
        page.getByRole(state === 'occupied' ? 'menuitem' : 'link', { name: '新增租約' }),
      ).toBeVisible();
      await shot(`property-workbench-create-lease-${state}-${width}`);
    });
  }
}
