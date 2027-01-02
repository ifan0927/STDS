import { collectionLease } from './collection-data';
import { activeLeasePath, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';
import type { LeaseDetails } from '../../src/app/api/generated/client/model';

test('lease rent and change history', async ({ page, api, shot }) => {
  const lease: LeaseDetails = {
    ...collectionLease(),
    endDate: '2027-12-31',
    daysToEnd: 368,
    nextRent: { startDate: '2027-07-01', monthlyRent: 6000 },
    changes: [
      {
        kind: 'rent',
        changedAt: '2026-12-24T01:00:00Z',
        changedByName: '林雅琪',
        effectiveStart: '2027-07-01',
        previousMonthlyRent: 5800,
        newMonthlyRent: 6000,
      },
      {
        kind: 'renewal',
        changedAt: '2026-12-23T01:00:00Z',
        changedByName: '林雅琪',
        previousEndDate: '2026-12-31',
        newEndDate: '2027-12-31',
        previousMonthlyRent: 5800,
        newMonthlyRent: 5800,
      },
    ],
  };
  api({ ...loggedIn, ...tabReplies, [activeLeasePath]: { json: lease } });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await expect(page.getByText('異動紀錄')).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
  expect(page.viewportSize()?.width).toBe(1280);
  await shot('lease-changes');
});
