import type { WorkbenchRow } from '../../src/app/api/generated/client/model';
import { collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

const path = 'GET /api/v1/workbench-rows';
const me = { ...adminMe, allowedActions: ['leasing.room.list', 'leasing.lease.view'] };
const sample = tabReplies[path](new URLSearchParams('page=1')).json.items;
const active = sample.find((row) => row.room.number === 'A05')!;
const tenants = ['王小明', '陳小華', '蔡佳怡', '林思齊', '周柏宏', '徐雅惠'];
const due = [active, ...sample.filter((row) => row !== active && row.room.status === 'rentable')]
  .slice(0, 60)
  .map(({ room }, index): WorkbenchRow => {
    const overdueDays = [59, 52, 31, 30, 8, 7][index] ?? Math.floor((59 - index) / 8);
    const earliestDueDate = new Date(Date.UTC(2026, 2, 10 - overdueDays))
      .toISOString()
      .slice(0, 10);
    return {
      room,
      lease:
        index === 0
          ? active.lease
          : {
              ...active.lease!,
              id: '0193f0a0-0000-7000-8000-' + String(index).padStart(12, '0'),
              tenantName: tenants[(index - 1) % tenants.length],
            },
      due: {
        overdueDays,
        earliestDueDate,
        rentOutstanding: index === 0 ? 17400 : index % 3 === 2 ? 0 : 17250,
        depositOutstanding: index % 3 === 0 ? 0 : 11500,
      },
      allowedActions: [],
    };
  });

for (const width of [1280, 1920]) {
  for (const count of [60, 0]) {
    test(`workbench with ${count} due at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
      const lease = collectionLease();
      let collected = false;
      api({
        ...loggedIn,
        ...tabReplies,
        'GET /api/v1/me': { json: me },
        [path]: (query) => {
          if (query.get('view') !== 'due') return tabReplies[path](query);
          const items = due.slice(collected ? 1 : 0, count);
          return { json: { items, total: items.length, page: 1, pageSize: 100 } };
        },
        [activeLeasePath]: { json: lease },
        ['POST /api/v1/leases/' + lease.id + '/receipts']: () => {
          collected = true;
          for (const charge of lease.charges.slice(0, 3)) {
            charge.receivedAmount = charge.amountDue;
            charge.outstandingAmount = 0;
            charge.status = 'paid';
          }
          return { json: { receipts: [{ id: '1', amount: 17400 }], allowedActions: [] } };
        },
      });
      await page.goto('/workbench');
      await page.getByRole('link', { name: '物業工作台' }).click();
      await expect(page).toHaveURL(/view=due/);
      const list = page.locator('app-selectable-list');
      await expect(list.getByText(count ? '待收 60 筆' : '沒有待收款項')).toBeVisible();
      await expect(list.getByRole('option')).toHaveCount(count);
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`property-workbench-due-${count}-${width}`);
      if (!count) return;
      await list.getByRole('option').first().click();
      await page.getByRole('button', { name: /確認收款/ }).click();
      await expect(page.getByRole('button', { name: '下一筆：A01 王小明' })).toBeVisible();
      await expect(list.getByRole('option')).toHaveCount(59);
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`property-workbench-next-${width}`);
    });
  }
}
