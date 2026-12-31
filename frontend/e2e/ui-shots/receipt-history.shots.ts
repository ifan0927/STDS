import type { LeaseDetails, LeaseReceipt } from '../../src/app/api/generated/client/model';
import { activeLeasePath, adminMe, loggedIn, problem, tabReplies } from './fixtures';
import { expect, test } from './harness';

const replies = {
  ...loggedIn,
  ...tabReplies,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: [...adminMe.allowedActions, 'leasing.room.list', 'leasing.room.view'],
    },
  },
};
const lease = (tabReplies as Record<string, unknown>)[activeLeasePath] as { json: LeaseDetails };
const detail = lease.json;
const receipts: LeaseReceipt[] = detail.charges
  .flatMap((charge, i) => {
    const isDeposit = charge.kind === 'deposit';
    const parts = isDeposit ? 1 : 2;
    const entries = Array.from({ length: parts }, (_, part): LeaseReceipt => ({
      id: `0193f0a0-0000-7000-8000-${String(i * 10 + part).padStart(12, '0')}`,
      chargeId: charge.id,
      amount: charge.amountDue / parts,
      receivedDate: charge.dueDate,
      recordedAt: charge.dueDate + `T0${part + 2}:00:00Z`,
      handlerName: part ? '林雅琪' : '陳美玲',
      method: part ? 'transfer' : 'cash',
      isSettlement: false,
      allowedActions: [],
    }));
    if ([2, 4, 6, 8, 11].includes(i)) {
      entries.push({
        ...entries[0],
        id: `0193f0a0-0000-7000-8000-${String(i * 10 + 2).padStart(12, '0')}`,
        amount: 2950,
        recordedAt: charge.dueDate + 'T02:10:00Z',
        voidedAt: charge.dueDate + 'T02:12:00Z',
        voidedByName: '林雅琪',
        reason: '金額誤植',
      });
    }
    return entries;
  })
  .sort((a, b) => b.recordedAt.localeCompare(a.recordedAt));

for (const width of [1280, 1920]) {
  test(`workbench 30 receipts at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api({ ...replies, [activeLeasePath]: { json: { ...detail, receipts } } });
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    await page.getByRole('tab', { name: '繳款紀錄' }).click();
    const table = page.locator('app-receipt-history app-panel-table');
    const rows = table.locator('tbody tr:has(td:nth-child(6))');
    await expect(rows).toHaveCount(30);
    await expect(rows.locator('nz-tag')).toHaveText(Array(5).fill('已作廢'));
    await expect(table.locator('del')).toHaveCount(5);
    await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
    await page.getByRole('tab', { name: '繳款紀錄' }).evaluate((el) => el.scrollIntoView());
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    expect(await table.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
    await shot('workbench-receipts-' + width);
  });
}
for (const [state, number, message, response] of [
  ['empty', 'A05', '沒有繳款紀錄', lease],
  ['vacant', 'A10', '此房間目前沒有租約', lease],
  ['loading', 'A05', '載入中', 'pending'],
  ['error', 'A05', '無法讀取租約', problem(500, '無法讀取租約', 'internal')],
  ['forbidden', 'A05', '您沒有檢視此頁的權限', problem(403, '沒有權限', 'forbidden')],
  ['not-found', 'A05', '找不到此租約', problem(404, '找不到此租約', 'leasing.lease_not_found')],
] as const) {
  test('workbench receipts ' + state, async ({ page, api, shot }) => {
    api({ ...replies, [activeLeasePath]: response });
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: number }).click();
    await page.getByRole('tab', { name: '繳款紀錄' }).click();
    await expect(
      page.locator('app-grid-item:last-child app-panel:last-child').getByText(message),
    ).toBeVisible();
    await shot('workbench-receipts-' + state);
  });
}
