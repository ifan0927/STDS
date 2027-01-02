import { activeLeasePath, adminMe, leaseDetails, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';
import type { LeaseDetails } from '../../src/app/api/generated/client/model';

test('lease rent and change history', async ({ page, api, shot }) => {
  const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
  const row = json.items.find((item) => item.room.number === 'A05')!;
  const terms = { ...row.lease!, startDate: '2026-08-01', endDate: '2027-07-31', daysToEnd: 215 };
  const details = leaseDetails(terms, row.room);
  details.rentCharges[11].amountDue = 6000;
  Object.assign(details.charges[11], {
    monthlyRent: 6000,
    amountDue: 6000,
    originalAmount: 6000,
    receivedAmount: 0,
    outstandingAmount: 6000,
    status: 'upcoming',
  });
  const lease: LeaseDetails = {
    ...details,
    rentTotalAmount: 69800,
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
        newEndDate: '2027-07-31',
        previousMonthlyRent: 5800,
        newMonthlyRent: 5800,
      },
    ],
  };
  const me = {
    ...adminMe,
    allowedActions: [
      ...adminMe.allowedActions,
      'leasing.property.list',
      'leasing.room.list',
      'leasing.room.view',
    ],
  };
  api({
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/workbench-rows': (query: URLSearchParams) => {
      const reply = tabReplies['GET /api/v1/workbench-rows'](query);
      return {
        json: {
          ...reply.json,
          items: reply.json.items.map((item) =>
            item.lease?.id === terms.id ? { ...item, lease: terms } : item,
          ),
        },
      };
    },
    'GET /api/v1/me': { json: me },
    [activeLeasePath]: { json: lease },
  });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await expect(page.getByText('異動紀錄')).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
  expect(page.viewportSize()?.width).toBe(1280);
  const history = page.getByText('異動紀錄');
  await history.scrollIntoViewIfNeeded();
  await expect(history).toBeInViewport();
  await expect(page.getByText('$5,800（2027-07-01 起 $6,000）')).toBeInViewport();
  await shot('lease-changes');
});
