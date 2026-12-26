import { facilityPage, loggedIn, problem } from './fixtures';
import { expect, test } from './harness';

const list = 'GET /api/v1/facilities';
const create = 'POST /api/v1/facilities';
const first = facilityPage.items[0];
const rename = create + '/' + first.id + '/rename';
const duplicate = '此清單已有同名的設施';
const code = 'leasing.facility_name_taken';
const conflict = problem(409, duplicate, code, [{ field: 'name', message: duplicate, code }]);
const original = { ...loggedIn, [list]: { json: facilityPage } };

function updated(item: typeof first) {
  const items = facilityPage.items.map((row) => (row.id === item.id ? item : row));
  return { ...loggedIn, [list]: { json: { ...facilityPage, items } } };
}

test.beforeEach(async ({ api, page }) => {
  api(original);
  await page.goto('/facilities');
  await expect(page.getByText('改名').first()).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
});

test('create and resend an unknown result once', async ({ page, shot, api }) => {
  await page.getByText('新增設施').click();
  const save = page.getByText('儲存', { exact: true });
  await expect(save).toBeVisible();
  await expect(page.getByText('最多 20 字')).toBeVisible();
  await shot('facility-create');
  await save.click();
  await expect(page.locator('.ant-form-item-explain-error')).toHaveText([
    '請選擇清單',
    '請填寫名稱',
  ]);
  await shot('facility-field-errors');
  await page.locator('nz-select').click();
  await page.getByText('公共設施').click();
  api({ ...original, [create]: conflict });
  await page.locator('#name').fill('電梯');
  await save.click();
  await expect(page.locator('.ant-form-item-explain-error')).toHaveText([duplicate]);
  await shot('facility-create-failed');
  api({ ...original, [create]: problem(503, '系統暫時無法處理您的要求。', 'platform.internal') });
  await page.locator('#name').fill('飲水機');
  await save.click();
  await expect(page.locator('#name')).toBeDisabled();
  await expect(page.locator('#category')).toBeDisabled();
  await expect(save).toHaveCount(0);
  await shot('facility-unknown');
  const added = {
    ...first,
    id: '0193f0a0-0000-7000-8000-000000000020',
    name: '飲水機',
    category: 'public',
  };
  const items = [...facilityPage.items, added];
  api({
    ...loggedIn,
    [create]: { json: added, status: 201 },
    [list]: { json: { ...facilityPage, items, total: items.length } },
  });
  await page.getByRole('button', { name: '重新送出' }).click();
  await expect(page.getByText('已儲存')).toBeVisible();
  await expect(page.locator('tr').filter({ hasText: '飲水機' })).toHaveText([/公共設施/]);
  await shot('facility-success', { fullPage: true });
});

test('rename in place after correcting the field error', async ({ page, shot, api }) => {
  await expect(page.getByText('刪除')).toHaveCount(0);
  await page.getByText('改名').first().click();
  const dialog = page.getByRole('dialog');
  const name = dialog.locator('input');
  await expect(name).toHaveValue('冷氣');
  await expect(dialog.getByText('最多 20 字')).toBeVisible();
  await shot('facility-rename');
  await name.fill('字'.repeat(21));
  await name.blur();
  await expect(dialog.getByText('名稱最多 20 字')).toBeVisible();
  await name.fill('');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(dialog.locator('.ant-form-item-explain-error')).toHaveText('請填寫名稱');
  await shot('facility-rename-error');
  api({ ...original, [rename]: conflict });
  await name.fill('床組');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(dialog.locator('.ant-form-item-explain-error')).toHaveText(duplicate);
  await shot('facility-rename-failed');
  const renamed = { ...first, name: '分離式冷氣' };
  api({ ...updated(renamed), [rename]: { json: renamed } });
  await name.fill('分離式冷氣');
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(page.locator('td').first()).toHaveText('分離式冷氣');
});

test('confirm status changes and leave failed rows unchanged', async ({ page, shot, api }) => {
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
    const inactive: typeof first = {
      ...first,
      status: 'inactive',
      allowedActions: ['leasing.facility.restore'],
    };
    const target = facilityPage.items.find((item) => item.name === name)!;
    const operation = state === 'restore' ? 'restore' : 'deactivate';
    const path = create + '/' + target.id + '/' + operation;
    if (state === 'failure') {
      api({
        ...original,
        [path]: problem(409, '設施項目目前的狀態不允許此操作', 'leasing.facility_state'),
      });
    } else {
      const changed = state === 'disable' ? inactive : first;
      api({ ...updated(changed), [path]: { json: changed } });
    }
    await dialog.getByText(verb, { exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(row.locator('nz-tag')).toHaveText(state === 'disable' ? '已停用' : '使用中');
  }
  await expect(page.getByText('設施項目目前的狀態不允許此操作')).toBeVisible();
  await shot('facility-action-failed');
});
