import { addDeposit, collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

test('LEASE-037 shows the voided status when a listed lease was just voided', async ({
  page,
  api,
  shot,
}) => {
  // The workbench list predates the void. The detail request reads the new status.
  const lease = collectionLease();
  addDeposit(lease);
  lease.status = 'voided';
  lease.allowedActions = [];
  for (const charge of lease.charges) charge.allowedActions = [];
  lease.receipts = [];
  api({
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/me': {
      json: {
        ...adminMe,
        allowedActions: ['leasing.room.list', 'leasing.room.view', 'leasing.lease.view'],
      },
    },
    [activeLeasePath]: { json: lease },
  });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await expect(page.locator('app-lease-data nz-descriptions nz-tag')).toHaveText('已作廢');
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  await shot('voided-lease-status');
});
