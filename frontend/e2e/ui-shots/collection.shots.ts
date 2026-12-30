import { adminMe, loggedIn } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: ['leasing.room.list', 'leasing.lease.view', 'leasing.lease.create'],
};
const cases = [
  ['three', 7, '確認收款 $17,400'],
  ['partial', 8, '已收 $5,000'],
  ['deposit', 45, '確認收款 $17,400'],
  ['errors', 7, '確認收款 $17,400'],
  ['paid', 65, '此租約沒有未收款項'],
  ['vacant', 67, '此房間目前沒有租約'],
] as const;

for (const width of [1280, 1920]) {
  for (const [name, room, waitFor] of cases) {
    test(`collection ${name} at ${width}`, async ({ page, api, shot }) => {
      api({ ...loggedIn, 'GET /api/v1/me': { json: me } });
      await page.setViewportSize({ width, height: 960 });
      const id = String(room).padStart(12, '0');
      const view = room >= 65 ? 'all' : 'pending';
      await page.goto(`/workbench?collection&view=${view}&room=0193f0b0-0000-7000-8000-${id}`);
      const panel = page.locator('app-grid-item:last-child > app-panel').first();
      await expect(panel.getByText(waitFor)).toBeVisible();
      if (name === 'partial') {
        await panel.locator('#amount-0').fill('700');
        await panel.getByLabel('以此金額結清').check();
        await expect(panel.getByText('尚差 $100')).toBeVisible();
      }
      if (name === 'errors') {
        await panel.locator('#amount-0').fill('');
        await panel.locator('#amount-1').fill('0');
        await panel.locator('#amount-2').fill('6000');
        await panel.locator('#received').fill('2099-01-01');
        await panel.getByRole('button', { name: /確認收款/ }).click();
        await expect(panel.locator('#amount-0')).toBeFocused();
        for (const message of [
          '請填寫金額',
          '金額須為大於 0 的整數',
          '最多可收 $5,800，超出的 $200 請另記於下一期',
          '收款日期不可晚於今天',
        ]) {
          await expect(panel.getByText(message)).toBeVisible();
        }
      }
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`collection-${name}-${width}`, { fullPage: true });
    });
  }
}

test('collection receipt, void and adjustment', async ({ page, api, shot }) => {
  api({ ...loggedIn, 'GET /api/v1/me': { json: me } });
  await page.goto('/workbench?collection');
  await expect(page.getByText('待收 60 筆')).toBeVisible();
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await page.getByText('確認收款 $17,250').click();
  await expect(page.getByText('已收 A05 王小明 $17,250')).toBeVisible();
  await expect(page.getByText('待收 59 筆')).toBeVisible();
  await shot('collection-received');
  await page.getByText('下一筆：A06 陳小華').click();
  // A05's unchecked next period also has #amount-0 until the new draft renders.
  await expect(page.locator('.ant-card-head-title')).toHaveText('和安大樓 A06 陳小華');
  await expect(page.locator('#select-charge')).toBeChecked();
  await page.locator('#amount-0').fill('17150');
  await page.getByLabel('以此金額結清').check();
  await page.getByText('確認收款 $17,150').click();
  await page.getByText('顯示各期明細').click();
  const adjust = page.getByRole('button', { name: '調整應繳' });
  await expect(adjust.first()).toBeDisabled();
  await expect(page.getByText('此款項已有收款，請先作廢收款紀錄')).toBeVisible();
  await page.getByRole('tab', { name: '繳款紀錄' }).click();
  await page.getByRole('button', { name: '作廢' }).click();
  await page.getByText('確認作廢').click();
  await expect(page.getByText('請填寫作廢原因')).toBeVisible();
  await shot('collection-void');
  await page.locator('#void-reason').fill('金額誤植');
  await page.getByText('確認作廢').click();
  await expect(page.getByText('確認收款 $17,250')).toBeVisible();
  await page.getByRole('tab', { name: '租約' }).click();
  await page.getByText('顯示各期明細').click();
  await expect(adjust.first()).toBeEnabled();
  await adjust.nth(1).click();
  await page.locator('#adjust').fill('0');
  await page.locator('.ant-modal-footer .ant-btn-primary').click();
  await expect(page.getByText('免收')).toBeVisible();
  await shot('collection-adjusted', { fullPage: true });
});

for (const [name, selector, value, error] of [
  ['blank', '#amount-1', '', '請填寫金額'],
  ['invalid', '#amount-1', '0', '金額須為大於 0 的整數'],
  ['over', '#amount-1', '6000', '最多可收 $5,800，超出的 $200 請另記於下一期'],
  ['over-deposit', '#amount-0', '12000', '最多可收 $11,600'],
  ['none', '#select-charge', '', '請勾選要收款的項目'],
  ['no-date', '#received', '', '請填寫收款日期'],
  ['future', '#received', '2099-01-01', '收款日期不可晚於今天'],
]) {
  test(`collection field error ${name}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, 'GET /api/v1/me': { json: me } });
    await page.goto('/workbench?collection&room=0193f0b0-0000-7000-8000-000000000045');
    const field = page.locator(selector);
    if (name === 'none') {
      await field.uncheck();
      await page.locator('#charge-1').uncheck();
    } else {
      await field.fill(value);
      await expect(page.getByText(error, { exact: true })).toBeHidden();
    }
    await page.getByRole('button', { name: /確認收款/ }).click();
    await expect(page.getByText(error, { exact: true })).toBeVisible();
    await expect(field).toBeFocused();
    await expect(page.getByText('待收 60 筆')).toBeVisible();
    await shot('collection-error-' + name, { fullPage: true });
  });
}

test('voiding the earlier payment reopens a settled period', async ({ page, api, shot }) => {
  api({ ...loggedIn, 'GET /api/v1/me': { json: me } });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  const amount = page.locator('#amount-0');
  await amount.fill('5000');
  await page.getByText('確認收款 $5,000').click();
  await expect(amount).toHaveValue('12250');
  await amount.fill('12000');
  await page.getByLabel('以此金額結清').check();
  await page.getByText('確認收款 $12,000').click();
  await page.getByText('顯示各期明細').click();
  const firstPeriod = page.locator('app-lease-data app-panel-table tbody tr').first();
  await expect(firstPeriod).toContainText('已結清');
  await page.getByRole('tab', { name: '繳款紀錄' }).click();
  const earlier = page.getByRole('row').filter({ hasText: '$5,000' });
  await earlier.getByRole('button', { name: '作廢' }).click();
  await page.locator('#void-reason').fill('第一筆金額誤植');
  await page.getByText('確認作廢').click();
  await expect(amount).toHaveValue('5250');
  await expect(page.getByText('確認收款 $5,250')).toBeVisible();
  await page.getByRole('tab', { name: '租約' }).click();
  await page.getByText('顯示各期明細').click();
  await expect(firstPeriod).toContainText('逾期');
  await shot('collection-void-earlier', { fullPage: true });
});
