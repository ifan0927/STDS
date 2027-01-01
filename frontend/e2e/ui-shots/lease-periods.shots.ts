import type { LeaseReceipt } from '../../src/app/api/generated/client/model';
import { allowUnpaidAdjustments, collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, problem, tabReplies } from './fixtures';
import { expect, test } from './harness';

const periods = [
  { name: 'monthly', date: '2026-01-10 至 2026-02-09', label: '月繳租金' },
  { name: 'quarterly', date: '2026-02-10 至 2026-05-09', label: '季繳租金' },
];

function mixedLease() {
  const lease = collectionLease();
  lease.cycle = 'quarterly';
  lease.billingHalfMonths = 6;
  lease.amountDue = 17400;
  lease.endDate = '2026-05-09';
  lease.rentTotalAmount = 23200;
  lease.charges = lease.charges.slice(0, 2);
  Object.assign(lease.charges[1], {
    cycle: 'quarterly',
    endDate: lease.endDate,
    originalAmount: 17400,
    amountDue: 17400,
    outstandingAmount: 17400,
  });
  lease.rentCharges = lease.charges.map((c) => ({
    startDate: c.startDate!,
    endDate: c.endDate!,
    dueDate: c.dueDate,
    amountDue: c.amountDue,
  }));
  return lease;
}

function withReceipts() {
  const lease = mixedLease();
  lease.receipts = lease.charges.map((charge, i): LeaseReceipt => {
    charge.receivedAmount = 1000;
    charge.outstandingAmount -= 1000;
    return {
      id: '0193f0a0-0000-7000-8000-00000000012' + i,
      chargeId: charge.id,
      kind: charge.kind,
      cycle: charge.cycle,
      startDate: charge.startDate,
      endDate: charge.endDate,
      amount: 1000,
      method: 'transfer',
      receivedDate: '2026-03-10',
      recordedAt: '2026-03-10T0' + (2 - i) + ':00:00Z',
      handlerName: '陳美玲',
      isSettlement: false,
      allowedActions: ['leasing.receipt.void'],
    };
  });
  return lease;
}

function replies(lease: ReturnType<typeof mixedLease>) {
  return {
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/me': {
      json: {
        ...adminMe,
        allowedActions: ['leasing.room.list', 'leasing.room.view', 'leasing.lease.view'],
      },
    },
    [activeLeasePath]: { json: lease },
  };
}

test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
  await page.setViewportSize({ width: 1280, height: 960 });
});

test('LEASE-030 collection item names follow each charge', async ({ page, api, shot }) => {
  api(replies(mixedLease()));
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  for (const { label, date } of periods) {
    const row = page.locator('app-collection-panel tbody tr').filter({ hasText: date });
    await expect(row.locator('td:first-child label')).toHaveText(label);
  }
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  await shot('mixed-period-collection');
});

test('LEASE-030 duplicate warning names both matching periods', async ({ page, api, shot }) => {
  const lease = withReceipts();
  const code = 'leasing.receipt_possible_duplicate';
  const message = '已有相同日期、金額與方式的收款，請確認是否重複';
  api({
    ...replies(lease),
    ['POST /api/v1/leases/' + lease.id + '/receipts']: problem(409, message, code, [
      { field: 'items[0].amount', code, message },
    ]),
  });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await page.locator('#amount-0').fill('1000');
  await page.locator('#charge-1').uncheck();
  await page.getByRole('button', { name: '確認收款 $1,000' }).click();
  const dialog = page.getByRole('dialog', { name: '可能重複收款，仍要記錄嗎？' });
  for (const { label, date } of periods) {
    await expect(dialog).toContainText(
      `已有 2026-03-10 ${label} ${date} 匯款 $1,000（陳美玲 登記）。`,
    );
  }
  await shot('mixed-period-duplicate');
});

test('LEASE-030 lease tab keeps the current cycle', async ({ page, api, shot }) => {
  api(replies(mixedLease()));
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  const field = page.locator('app-lease-data .ant-descriptions-item').filter({ hasText: '繳法' });
  await expect(field.locator('.ant-descriptions-item-content')).toHaveText('季繳');
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  await shot('mixed-period-lease');
});

for (const { name, date, label } of periods) {
  test(`LEASE-030 adjustment title for ${name} rent`, async ({ page, api, shot }) => {
    const lease = mixedLease();
    allowUnpaidAdjustments(lease);
    api(replies(lease));
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    await page.getByRole('button', { name: /顯示各期明細/ }).click();
    const row = page.locator('app-lease-data tbody tr').filter({ hasText: date });
    await row.getByRole('button', { name: '調整' }).click();
    await expect(page.getByRole('dialog').locator('.ant-modal-title')).toHaveText(
      `調整應繳：${label} ${date}`,
    );
    await shot('mixed-period-adjust-' + name);
  });
}

test('LEASE-041 history keeps the voided receipt from the replaced month', async ({
  page,
  api,
  shot,
}) => {
  const lease = withReceipts();
  lease.receipts.push({
    ...lease.receipts[0],
    id: '0193f0a0-0000-7000-8000-000000000123',
    chargeId: '0193f0a0-0000-7000-8000-000000000099',
    startDate: '2026-02-10',
    endDate: '2026-03-09',
    receivedDate: '2026-02-10',
    recordedAt: '2026-02-10T01:00:00Z',
    voidedAt: '2026-02-10T01:05:00Z',
    voidedByName: '林雅琪',
    reason: '金額誤植',
    allowedActions: [],
  });
  api(replies(lease));
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await page.getByRole('tab', { name: '繳款紀錄' }).click();
  const rows = page.locator('app-receipt-history tbody tr:has(td:nth-child(2))');
  const voided = rows.filter({ hasText: '已作廢' });
  await expect(voided.locator('td:nth-child(2)')).toHaveText('月繳租金 2026-02-10 至 2026-03-09');
  await expect(rows.locator('td:nth-child(2)')).toHaveText([
    '月繳租金 2026-01-10 至 2026-02-09',
    '季繳租金 2026-02-10 至 2026-05-09',
    '月繳租金 2026-02-10 至 2026-03-09',
  ]);
  await shot('mixed-period-history', { fullPage: true });
});

for (const [index, { name, date, label }] of periods.entries()) {
  test(`LEASE-041 history and void title use the ${name} receipt even with a conflicting charge`, async ({
    page,
    api,
    shot,
  }) => {
    const lease = withReceipts();
    // Deliberately disagree on both dates and cycle to detect a charge lookup.
    lease.receipts[index].chargeId = lease.charges[1 - index].id;
    api(replies(lease));
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    await page.getByRole('tab', { name: '繳款紀錄' }).click();
    const row = page.locator('app-receipt-history tbody tr').nth(index);
    await expect.soft(row.locator('td:nth-child(2)')).toHaveText(`${label} ${date}`);
    await row.getByRole('button', { name: '作廢' }).click();
    await expect(page.getByRole('dialog').locator('.ant-modal-title')).toHaveText(
      `作廢收款：${label} ${date} $1,000`,
    );
    await shot('mixed-period-void-' + name);
  });
}
