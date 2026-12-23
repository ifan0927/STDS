import { facilityPage, loggedIn } from './fixtures';
import { expect, test } from './harness';

test.beforeEach(async ({ api, page }) => {
  api({ ...loggedIn, 'GET /api/v1/facilities': { json: facilityPage } });
  await page.goto('/facilities');
  await page.getByText('走查範例', { exact: true }).click();
  await expect(page.getByText('改名').first()).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
});

test('create and resend an unknown result once', async ({ page, shot }) => {
  await page.getByText('新增設施').click();
  const save = page.getByText('儲存', { exact: true });
  await expect(save).toBeVisible();
  await shot('facility-create');
  await save.click();
  await expect(page.locator('.ant-form-item-explain-error')).toHaveText([
    '請選擇清單',
    '請填寫名稱',
  ]);
  await shot('facility-field-errors');
  await page.locator('nz-select').click();
  await page.getByText('公共設施').click();
  await page.locator('#name').fill('失敗');
  await save.click();
  await expect(page.getByText('無法儲存設施，請稍後再試。')).toBeVisible();
  await shot('facility-create-failed');
  await page.locator('#name').fill('結果未知');
  await save.click();
  await expect(page.locator('#name')).toBeDisabled();
  await expect(page.locator('#category')).toBeDisabled();
  await expect(save).toHaveCount(0);
  await shot('facility-unknown');
  await page.getByRole('button', { name: '重新送出' }).click();
  await expect(page.getByText('已儲存')).toBeVisible();
  await expect(page.locator('tr').filter({ hasText: '結果未知' })).toHaveText([/公共設施/]);
  await shot('facility-success');
});

test('rename in place after correcting the field error', async ({ page, shot }) => {
  await expect(page.getByText('刪除')).toHaveCount(0);
  await page.getByText('改名').first().click();
  const dialog = page.getByRole('dialog');
  const name = dialog.locator('input');
  await expect(name).toHaveValue('冷氣');
  await shot('facility-rename');
  await name.fill('');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(dialog.locator('.ant-form-item-explain-error')).toHaveText('請填寫名稱');
  await shot('facility-rename-error');
  await name.fill('失敗');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(dialog.getByText('無法儲存設施，請稍後再試。')).toBeVisible();
  await shot('facility-rename-failed');
  await name.fill('分離式冷氣');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(page.locator('td').first()).toHaveText('分離式冷氣');
});

test('confirm status changes and leave failed rows unchanged', async ({ page, shot }) => {
  for (const [name, verb, state] of [
    ['冷氣', '停用', 'disable'],
    ['冷氣', '恢復', 'restore'],
    ['門禁設備', '停用', 'failure'],
  ]) {
    await expect(page.locator('.ant-message-success')).toHaveCount(0);
    const row = page.locator('tr').filter({ hasText: name });
    await row.getByText(verb, { exact: true }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('停用後不能再勾選這項設施，已勾選的不受影響');
    if (state !== 'failure') await shot('facility-confirm-' + state);
    await dialog.getByText(verb, { exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(row.locator('nz-tag')).toHaveText(state === 'disable' ? '已停用' : '使用中');
  }
  await expect(page.getByText('無法變更設施狀態，請稍後再試。')).toBeVisible();
  await shot('facility-action-failed');
});
