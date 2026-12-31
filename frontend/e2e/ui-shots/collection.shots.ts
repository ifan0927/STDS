import { addDeposit, collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: ['leasing.room.list', 'leasing.lease.view', 'leasing.lease.create'],
};
const cases = [
  ['three', '今日到期'],
  ['partial', '已收 $5,000'],
  ['deposit', '押金'],
  ['errors', '今日到期'],
  ['paid', '此租約沒有未收款項'],
  ['vacant', '此房間目前沒有租約'],
] as const;

for (const width of [1280, 1920]) {
  for (const [name, waitFor] of cases) {
    test(`collection ${name} at ${width}`, async ({ page, api, shot }) => {
      const lease = collectionLease();
      if (name === 'deposit') {
        lease.charges.forEach((item, i) => {
          item.status = i === 0 ? 'due_today' : 'upcoming';
          item.overdueDays = 0;
        });
        addDeposit(lease);
      }
      if (name === 'partial') {
        lease.charges[0].receivedAmount = 5000;
        lease.charges[0].outstandingAmount = 800;
      }
      if (name === 'paid') {
        for (const item of lease.charges) {
          item.status = 'paid';
          item.overdueDays = 0;
          item.receivedAmount = item.amountDue;
          item.outstandingAmount = 0;
        }
      }
      api({
        ...loggedIn,
        ...tabReplies,
        'GET /api/v1/me': { json: me },
        [activeLeasePath]: { json: lease },
      });
      await page.clock.setFixedTime(
        new Date((name === 'deposit' ? lease.startDate : '2026-03-10') + 'T04:00:00Z'),
      );
      await page.setViewportSize({ width, height: 960 });
      await page.goto('/workbench');
      const room = name === 'vacant' ? 'A10' : 'A05';
      await page.getByRole('option').filter({ hasText: room }).click();
      const panel = page.locator('app-grid-item:last-child > app-panel').first();
      await expect(panel.getByText(waitFor)).toBeVisible();
      if (name === 'partial') {
        await panel.locator('#amount-0').fill('700');
        await panel.getByLabel('以此金額結清').check();
        await expect(panel.getByText('尚差 $100')).toBeVisible();
      }
      if (name === 'errors') {
        for (const [selector, value, message] of [
          ['#amount-0', '', '請填寫金額'],
          ['#amount-1', '0', '金額須為大於 0 的整數'],
          ['#amount-2', '6000', '最多可收 $5,800，超出的 $200 請另記於下一期'],
          ['#received', '2099-01-01', '收款日期不可晚於今天'],
        ]) {
          await panel.locator(selector).fill(value);
          await panel.locator(selector).blur();
          await expect(panel.getByText(message)).toBeVisible();
        }
      }
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`collection-${name}-${width}`, { fullPage: true });
    });
  }
}
