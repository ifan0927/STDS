import { adminMe, loggedIn } from './fixtures';
import { expect, test } from './harness';

const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: { ...adminMe, allowedActions: [...adminMe.allowedActions, 'leasing.party.list'] },
  },
  'GET /api/v1/parties': { json: { items: [], total: 0, page: 1, pageSize: 20 } },
};

for (const [state, path, selector] of [
  ['new', 'new', '#name'],
  ['edit', 'sample/edit', 'button[nzDanger]'],
  ['readonly', 'readonly/edit', '#name:disabled'],
  ['loading', 'loading/edit', '.ant-spin-spinning'],
  ['error', 'error/edit', '.ant-alert-error'],
  ['not-found', 'missing/edit', '.ant-result-404'],
  ['forbidden', 'new', '.ant-result-403'],
  ['edit-forbidden', 'sample/edit', '.ant-result-403'],
]) {
  test('party form ' + state, async ({ page, api, shot }) => {
    api(state.endsWith('forbidden') ? loggedIn : session);
    await page.goto('/parties/' + path);
    await expect(page.locator(selector).first()).toBeVisible();
    await expect(page).toHaveURL('/parties/' + path);
    if (state !== 'loading')
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    await shot('party-form-' + state);
  });
}

test('five telephone numbers', async ({ page, api, shot }) => {
  api(session);
  await page.goto('/parties/sample/edit');
  const add = page.getByRole('button', { name: '新增電話' });
  const extra = ['02-2345-6790', '0922-417-528', '03-522-1688'];
  for (const [index, phone] of extra.entries()) {
    await add.click();
    const row = page.getByLabel(`第 ${index + 3} 筆電話`);
    await expect(row).toBeFocused();
    await row.fill(phone);
    await expect(row).toHaveValue(phone);
  }
  await expect(add).toBeDisabled();
  await shot('party-form-five');
});

for (const [state, name, wait] of [
  ['fields', '欄位錯誤', '請確認電話號碼。'],
  ['form-error', '表單錯誤', '客戶資料已變更，請重新載入。'],
  ['unknown', '結果未知', '無法確認是否已新增'],
]) {
  test('party save ' + state, async ({ page, api, shot }) => {
    api(session);
    await page.goto('/parties/new');
    await page.locator('#name').fill(name);
    await page.getByLabel('第 1 筆電話').fill('04-2233-4567');
    await page.getByText('新增電話').click();
    await page.getByLabel('第 2 筆電話').fill(state === 'fields' ? '000' : '0912-345-678');
    await page.getByText('儲存', { exact: true }).click();
    await expect(page.getByText(wait, { exact: true })).toBeVisible();
    await shot('party-form-' + state);
  });
}

test('party deletion confirmation and failure', async ({ page, api, shot }) => {
  api(session);
  await page.goto('/parties/blocked/edit');
  await page.getByText('刪除', { exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await shot('party-form-confirm');
  await dialog.getByText('刪除', { exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText('無法刪除此客戶，請稍後再試。')).toBeVisible();
  await expect(page.locator('#name')).toHaveValue('王小明');
  await shot('party-form-delete-error');
});

test('keyboard phone list walkthrough', async ({ page, api }) => {
  api(session);
  await page.goto('/parties/new');
  const add = page.getByRole('button', { name: '新增電話' });
  await expect(add).toBeVisible();
  const press = (key: string) => page.keyboard.press(key);
  for (let i = 0; i < 20 && !(await add.evaluate((el) => el === document.activeElement)); i++)
    await press('Tab');
  await expect(add).toBeFocused();
  await press('Enter');
  await expect(page.getByLabel('第 2 筆電話')).toBeFocused();
  await press('Tab');
  await press('Tab');
  await expect(add).toBeFocused();
  await press('Space');
  await expect(page.getByLabel('第 3 筆電話')).toBeFocused();
  await page.keyboard.type('035221688');
  await press('Shift+Tab');
  await expect(page.getByLabel('移除第 2 筆')).toBeFocused();
  await press('Enter');
  const next = page.getByLabel('第 2 筆電話');
  await expect(next).toBeFocused();
  await expect(next).toHaveValue('035221688');
  await press('Tab');
  await press('Space');
  await expect(add).toBeFocused();
});

test('create, find, edit and delete a company during the walkthrough', async ({ page, api }) => {
  api(session);
  const query = '?q=大明&category=company';
  await page.goto('/parties/new' + query);
  await page.getByText('公司', { exact: true }).click();
  await page.locator('#name').fill('大明有限公司');
  await page.getByLabel('第 1 筆電話').fill('04-2233-4567');
  await page.getByText('新增電話').click();
  await page.getByLabel('第 2 筆電話').fill('000');
  const save = page.getByText('儲存', { exact: true });
  await save.click();
  await expect(page.getByText('請確認電話號碼。')).toBeVisible();
  await page.getByLabel('第 2 筆電話').fill('0912-345-678');
  await save.click();
  await expect(page).toHaveURL('/parties' + query);
  await expect(page.getByText('已儲存')).toBeVisible();
  await expect(page.getByText('等 2 筆', { exact: false })).toBeVisible();
  const edit = page.getByText('編輯', { exact: true });
  await edit.click();
  await page.getByLabel('移除第 1 筆').click();
  await save.click();
  await expect(page.getByText('0912-345-678', { exact: true })).toBeVisible();
  await edit.click();
  await page.getByText('返回清單').click();
  await expect(page).toHaveURL('/parties' + query);
  await edit.click();
  await page.getByText('刪除', { exact: true }).click();
  await page.getByRole('dialog').getByText('刪除', { exact: true }).click();
  await expect(page.getByText('沒有符合條件的客戶')).toBeVisible();
});
