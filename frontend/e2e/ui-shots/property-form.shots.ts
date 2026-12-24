import type { Party, Property } from '../../src/app/api/generated/client/model';
import { properties } from './property-list-data';
import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test } from './harness';

function party(
  index: number,
  name: string,
  phones: string[],
  category: Party['category'] = 'person',
): Party {
  return {
    id: `0193f0a0-0000-7000-8000-00000000000${index}`,
    name,
    phones,
    category,
    allowedActions: [],
  };
}
const parties = [
  party(0, '林怡君', ['0912-345-678', '02-2345-6789']),
  party(1, '林怡君', ['0933-456-789']),
  party(2, '許文清', []),
  party(
    3,
    '臺灣北區住宅及商業不動產開發經營管理顧問股份有限公司臺北市中正區和平東路都市更新與資產服務第一分公司',
    ['02-2233-4567'],
    'company',
  ),
];
const session = {
  'GET /api/v1/parties': { json: { items: parties, page: 1, pageSize: 20, total: parties.length } },
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: [
        'leasing.property.list',
        'leasing.property.create',
        'leasing.party.list',
        'leasing.party.create',
      ],
    },
  },
};
const url = '/properties/new';
const longNote = '每週三上午檢查電梯。'.repeat(200);
const duplicate = '幸福大樓';
const duplicateError = {
  field: 'name',
  code: 'leasing.property_name_taken',
  message: '物業名稱重複，請改用其他名稱。',
};
const replies: Record<string, ReturnType<typeof problem>> = {
  fields: problem(422, '請修正以下欄位。', 'leasing.property_party_phone_required', [
    duplicateError,
    {
      field: 'landlordId',
      code: 'leasing.property_party_phone_required',
      message: '房東沒有電話。',
    },
  ]),
  'form-error': problem(403, '您沒有新增物業的權限。', 'platform.forbidden'),
  unknown: problem(503, '伺服器暫時無法回應。', 'internal'),
};
const cases = [
  ['fields', duplicate, '物業名稱重複，請改用其他名稱。'],
  ['form-error', '表單錯誤', '您沒有新增物業的權限。'],
  ['unknown', '結果未知', '無法確認是否已新增'],
];

test('property form forbidden in place', async ({ page, api, shot }) => {
  api(loggedIn);
  await page.goto(url);
  await expect(page.locator('.ant-result-403')).toBeVisible();
  await expect(page).toHaveURL(url);
  await expect(page.locator('app-property-form-page form')).toHaveCount(0);
  await shot('property-form-forbidden');
});

test('property form new and landlord options', async ({ page, api, shot }) => {
  api(session);
  await page.goto(url);
  await expect(page.locator('#name')).toBeVisible();
  await expect(page.getByText('儲存', { exact: true })).toBeEnabled();
  const dimensions = await page.evaluate(() => {
    const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
    return {
      width: box('#name').width,
      gap: box('app-form-page app-panel').top - box('h1').bottom,
      headingGap: box('nz-form-item').top - box('h2').bottom,
    };
  });
  expect(dimensions).toEqual({ width: 640, gap: 16, headingGap: 16 });
  await shot('property-form-new', { fullPage: true });
  await page.locator('#landlordId').click();
  await expect(page.getByText('林怡君', { exact: true })).toHaveCount(2);
  await expect(page.getByText('個人，沒有電話')).toBeVisible();
  await expect(page.getByText('個人，0912-345-678（共 2 筆）')).toBeVisible();
  const company = page.locator('div[title^="臺灣北區"]');
  await expect(company).toBeVisible();
  expect((await company.getAttribute('title'))?.length).toBe(50);
  await shot('property-form-landlords');
});

for (const [state, name, message] of cases) {
  test('property form ' + state, async ({ page, api, shot }) => {
    api({ ...session, 'POST /api/v1/properties': replies[state] });
    await page.goto(url);
    await page.locator('#name').fill(name);
    await page.locator('#address').fill('臺北市中正區和平東路 12 號');
    await page.locator('#landlordId').click();
    await page
      .getByText(state === 'fields' ? '許文清' : '臺灣北區', { exact: false })
      .first()
      .click();
    await page.locator('#facilityNote').fill(longNote);
    await expect(page.locator('#facilityNote')).toHaveValue(longNote);
    await page.locator('#facilityNote').press('Control+Home');
    await page.getByText('儲存', { exact: true }).click();
    await expect(page.getByText(message, { exact: true })).toBeVisible();
    await expect(page.locator('.ant-btn-loading')).toHaveCount(0);
    if (state === 'fields') await expect(page.getByText('房東沒有電話。')).toBeVisible();
    if (state === 'unknown') {
      await expect(page.locator('#landlordId')).toBeDisabled();
      await expect(page.locator('app-record-select [title^="臺灣北區"]')).toBeVisible();
    }
    await page.evaluate(() => window.scrollTo(0, 0));
    await shot('property-form-' + state, { fullPage: true });
  });
}

test('open from a filtered list, clear a contact, correct the name and return', async ({
  page,
  api,
  shot,
}) => {
  const list = {
    ...session,
    'GET /api/v1/properties': {
      json: { page: 2, pageSize: 20, total: 21, items: [properties[1]] },
    },
  };
  api({
    ...list,
    'POST /api/v1/properties': problem(409, duplicateError.message, duplicateError.code, [
      duplicateError,
    ]),
  });
  const query = '?status=ended&page=2';
  await page.goto('/properties' + query);
  const add = page.getByRole('button', { name: '新增物業' });
  await expect(page.getByText('大安花園')).toBeVisible();
  await shot('property-form-entry');
  await add.click();
  await expect(page).toHaveURL(url + query);
  await page.getByText('返回清單').click();
  await expect(page).toHaveURL('/properties' + query);
  await add.click();
  await page.locator('#name').fill(duplicate);
  await page.locator('#address').fill('和平路 8 號');
  await page.locator('#landlordId').click();
  await page.getByText('個人，0933-456-789').click();
  await expect(page.getByText('許文清')).toHaveCount(0);
  await page.locator('#contactId').click();
  await page.getByText('許文清').click();
  await page.locator('#contactId').press('Backspace');
  await expect(page.locator('app-record-select').last()).not.toContainText('許文清');
  const save = page.getByText('儲存', { exact: true });
  await save.click();
  await expect(
    page
      .locator('nz-form-item')
      .filter({ has: page.locator('#name') })
      .getByText('物業名稱重複，請改用其他名稱。'),
  ).toBeVisible();
  const created: Property = {
    id: properties[0].id,
    name: '和平公寓',
    displayName: '和平公寓',
    shortName: '',
    address: '和平路 8 號',
    landlord: parties[1],
    note: '',
    facilityNote: '',
    facilities: [],
    allowedActions: [],
    status: 'managed',
  };
  api({ ...list, 'POST /api/v1/properties': { status: 201, json: created } });
  await page.locator('#name').fill('和平公寓');
  await save.click();
  await expect(page).toHaveURL('/properties' + query);
  await expect(page.getByText('已儲存')).toBeVisible();
});
