import type { Property } from '../../src/app/api/generated/client/model';
import { adminMe, facilityPage, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

const choices = facilityPage.items.filter((item) => item.category === 'public');
const inactive = { ...choices[0], status: 'inactive' as const };
const row = properties[4];
const property: Property = {
  id: row.id,
  name: '天晴大廈管理中心',
  shortName: row.displayName,
  displayName: row.displayName,
  status: row.status,
  address: row.address,
  allowedActions: row.allowedActions,
  blockedActions: [],
  landlord: {
    id: row.landlordId,
    name: row.landlordName,
    category: 'company',
    phones: ['02-22223333'],
  },
  contact: {
    id: '0193f0a1-0000-7000-8000-000000000043',
    name: '林怡君',
    category: 'person',
    phones: ['0912-345678'],
  },
  facilityNote: '電梯每月第二週保養。',
  facilities: [choices[2]],
  note: '平日上午聯絡。\n週末請先預約。',
};
const session = {
  ...loggedIn,
  'GET /api/v1/facilities': {
    json: { ...facilityPage, items: [inactive, ...choices.slice(1)], total: choices.length },
  },
  'GET /api/v1/me': {
    json: { ...adminMe, allowedActions: ['leasing.property.view', 'leasing.property.list'] },
  },
};
const url = '/properties/' + row.id + '/edit';
const endpoint = '/api/v1/properties/' + row.id;

test('edit an ended property and preserve the list on both exits', async ({ page, api, shot }) => {
  api({
    ...session,
    'GET /api/v1/properties': { json: { page: 2, pageSize: 20, total: 21, items: [row] } },
    ['GET ' + endpoint]: { json: property },
    ['PUT ' + endpoint]: { json: { ...property, note: '平日聯絡。' } },
  });
  const query = '?status=ended&page=2';
  const list = '/properties' + query;
  await page.goto(list);
  const edit = page.getByText('編輯', { exact: true });
  await edit.click();
  await expect(page).toHaveURL(url + query);
  await expect(page.locator('h1')).toHaveText('編輯物業');
  await expect(page.locator('#name')).toHaveValue(property.name);
  await expect(page.locator('app-record-select').last()).toContainText('林怡君');
  const save = page.getByText('儲存', { exact: true });
  await expect(save).toBeEnabled();
  await shot('property-edit-ready', { fullPage: true });
  await page.getByText('返回清單').click();
  await expect(page).toHaveURL(list);
  await edit.click();
  await page.locator('#note').fill('平日聯絡。');
  await save.click();
  await expect(page).toHaveURL(list);
  await expect(page.getByText('已儲存')).toBeVisible();
});

test('view a read-only property', async ({ page, api, shot }) => {
  api({ ...session, ['GET ' + endpoint]: { json: { ...property, allowedActions: [] } } });
  await page.goto(url);
  await expect(page.locator('#name')).toBeDisabled();
  await expect(page.locator('#contactId')).toBeDisabled();
  await expect(page.locator('app-record-select').first()).toContainText(row.landlordName);
  await expect(page.locator('app-record-select').last()).toContainText('林怡君');
  await expect(page.locator('app-property-form-page button[type=submit]')).toHaveCount(0);
  await expect(page.getByRole('checkbox', { name: '電梯' })).toBeChecked();
  await expect(page.locator('nz-checkbox-group input:disabled')).toHaveCount(2);
  await shot('property-edit-readonly', { fullPage: true });
});

const cases: [string, ApiReply, string][] = [
  ['loading', 'pending', '.ant-spin-spinning'],
  ['error', problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'), '.ant-alert-error'],
  ['not-found', problem(404, '找不到此物業', 'leasing.property_not_found'), '.ant-result-404'],
];
for (const [state, reply, selector] of cases) {
  test('edit property ' + state, async ({ page, api, shot }) => {
    api({ ...session, ['GET ' + endpoint]: reply });
    await page.goto(url);
    await expect(page.locator(selector)).toBeVisible();
    await expect(page.locator('app-property-form-page form')).toHaveCount(0);
    await shot('property-edit-' + state);
  });
}

test('deny edit URL in place without view permission', async ({ page, api, shot }) => {
  api(loggedIn);
  await page.goto(url);
  await expect(page.locator('.ant-result-403')).toBeVisible();
  await expect(page).toHaveURL(url);
  await expect(page.locator('app-property-form-page form')).toHaveCount(0);
  await shot('property-edit-forbidden');
});

test('inactive selection disappears after save and reopening', async ({ page, api, shot }) => {
  const saved = {
    ...session,
    ['GET ' + endpoint]: { json: property },
    ['PUT ' + endpoint]: { json: property },
    'GET /api/v1/properties': { json: { page: 1, pageSize: 20, total: 1, items: [row] } },
  };
  api({
    ...saved,
    ['GET ' + endpoint]: { json: { ...property, facilities: [inactive, choices[2]] } },
  });
  await page.goto(url);
  const washer = page.getByRole('checkbox', { name: '洗衣機（已停用）' });
  await expect(washer).toBeChecked();
  await shot('property-edit-inactive-facility', { fullPage: true });
  await washer.uncheck();
  const put = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname === endpoint,
  );
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page).toHaveURL('/properties');
  expect((await put).postDataJSON().facilityIds).toEqual([choices[2].id]);
  api(saved);
  await page.goto(url);
  await expect(page.getByRole('checkbox', { name: '電梯' })).toBeChecked();
  await expect(washer).toHaveCount(0);
});

test('facility rejection above the form retains edits', async ({ page, api }) => {
  const code = 'leasing.property_facility_unavailable';
  const message = '這個設施不能選用，請重新選擇';
  api({
    ...session,
    ['GET ' + endpoint]: { json: { ...property, facilities: [] } },
    ['PUT ' + endpoint]: problem(422, message, code, [{ field: 'facilityIds[0]', code, message }]),
  });
  await page.goto(url);
  const gate = page.getByRole('checkbox', { name: '門禁設備' });
  await gate.check();
  await page.locator('#note').fill('保留備註');
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page.locator('nz-alert:has(~ form)')).toHaveText([message]);
  await expect(gate).toBeChecked();
  await expect(page.locator('#note')).toHaveValue('保留備註');
});
