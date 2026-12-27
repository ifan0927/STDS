import type { Party } from '../../src/app/api/generated/client/model';
import { adminMe, loggedIn, peoplePage, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

const party: Party = {
  id: '0193f0a0-0000-7000-8000-000000000003',
  name: '王小明',
  category: 'person',
  phones: ['0912-345-678', '02-2345-6789'],
  allowedActions: ['leasing.party.update', 'leasing.party.delete'],
  blockedActions: [],
};
const path = '/api/v1/parties/' + party.id;
const editPath = '/parties/' + party.id + '/edit';
const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: [
        ...adminMe.allowedActions,
        'leasing.party.create',
        'leasing.party.view',
        'leasing.party.list',
      ],
    },
  },
};
const loaded = { ...session, ['GET ' + path]: { json: party } };
const cases: readonly { state: string; selector: string; reply?: ApiReply }[] = [
  { state: 'new', selector: '#name' },
  { state: 'edit', selector: 'app-action-button button.ant-btn-dangerous', reply: { json: party } },
  {
    state: 'readonly',
    selector: '#name:disabled',
    reply: { json: { ...party, allowedActions: [] } },
  },
  { state: 'loading', selector: '.ant-spin-spinning', reply: 'pending' },
  {
    state: 'error',
    selector: '.ant-alert-error',
    reply: problem(500, '無法載入客戶，請稍後再試。', 'internal'),
  },
  {
    state: 'not-found',
    selector: '.ant-result-404',
    reply: problem(404, '找不到此客戶', 'leasing.party_not_found'),
  },
  { state: 'forbidden', selector: '.ant-result-403' },
  { state: 'edit-forbidden', selector: '.ant-result-403' },
];

for (const { state, selector, reply } of cases) {
  test('party form ' + state, async ({ page, api, shot }) => {
    const url = reply || state === 'edit-forbidden' ? editPath : '/parties/new';
    const denied = state.endsWith('forbidden');
    const required = url === editPath ? 'leasing.party.view' : 'leasing.party.create';
    const actions = session['GET /api/v1/me'].json.allowedActions;
    api({
      ...session,
      'GET /api/v1/me': {
        json: {
          ...adminMe,
          allowedActions: denied ? actions.filter((action) => action !== required) : [required],
        },
      },
      ...(reply ? { ['GET ' + path]: reply } : {}),
    });
    await page.goto(url);
    await expect(page.locator(selector).first()).toBeVisible();
    await expect(page).toHaveURL(url);
    await expect(page.locator('h1')).toHaveText(url === editPath ? '編輯客戶' : '新增客戶');
    if (state === 'new') await expect(page.getByText('儲存', { exact: true })).toBeVisible();
    if (state !== 'loading')
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    await shot('party-form-' + state);
  });
}

test('rejects an invalid party address without a request', async ({ page, api }) => {
  api(session);
  await page.goto('/parties/a%2F..%2Fb/edit');
  await expect(page.locator('.ant-result-404')).toBeVisible();
});

test('five telephone numbers', async ({ page, api, shot }) => {
  api(loaded);
  await page.goto(editPath);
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

const phoneError = {
  field: 'phones[1]',
  code: 'leasing.party_phone_invalid',
  message: '請確認電話號碼。',
};
const saves: readonly { state: string; reply: ApiReply; wait: string }[] = [
  {
    state: 'fields',
    reply: problem(422, '請修正以下欄位。', 'leasing.party_name_invalid', [
      { field: 'name', code: 'leasing.party_name_invalid', message: '請確認客戶名稱。' },
      phoneError,
    ]),
    wait: phoneError.message,
  },
  {
    state: 'form-error',
    reply: problem(403, '您沒有新增客戶的權限。', 'platform.forbidden'),
    wait: '您沒有新增客戶的權限。',
  },
  {
    state: 'unknown',
    reply: problem(503, '伺服器暫時無法回應。', 'internal'),
    wait: '無法確認是否已新增',
  },
];

for (const { state, reply, wait } of saves) {
  test('party save ' + state, async ({ page, api, shot }) => {
    api({ ...session, 'POST /api/v1/parties': reply });
    await page.goto('/parties/new');
    await page.locator('#name').fill('林小華');
    await page.getByLabel('第 1 筆電話').fill('04-2233-4567');
    await page.getByText('新增電話').click();
    await page.getByLabel('第 2 筆電話').fill(state === 'fields' ? '000' : '0912-345-678');
    await page.getByText('儲存', { exact: true }).click();
    await expect(page.getByText(wait, { exact: true })).toBeVisible();
    await shot('party-form-' + state);
  });
}

test('party deletion confirmation and failure', async ({ page, api, shot }) => {
  api({ ...loaded, ['DELETE ' + path]: problem(409, '無法刪除此客戶，請稍後再試。', 'conflict') });
  await page.goto(editPath);
  await page.locator('#name').fill('王小明公司');
  await page.getByText('刪除', { exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await shot('party-form-confirm');
  await dialog.getByText('刪除', { exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText('無法刪除此客戶，請稍後再試。')).toBeVisible();
  await expect(page.locator('#name')).toHaveValue('王小明公司');
  await expect(page.getByLabel('第 2 筆電話')).toHaveValue(party.phones[1]);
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

test('create, find, edit and delete a company', async ({ page, api }) => {
  const company: Party = {
    ...party,
    name: '大明有限公司',
    category: 'company',
    phones: ['04-2233-4567', '0912-345-678'],
  };
  const updated = { ...company, phones: company.phones.slice(1) };
  function responses(item: Party) {
    return {
      ...session,
      ['GET ' + path]: { json: item },
      'GET /api/v1/parties': { json: { items: [item], total: 21, page: 2, pageSize: 20 } },
    };
  }
  api({
    ...session,
    'POST /api/v1/parties': problem(422, '請修正以下欄位。', phoneError.code, [phoneError]),
  });
  const query = '?q=大明&category=company&page=2';
  await page.goto('/parties/new' + query);
  await page.getByText('公司', { exact: true }).click();
  await page.locator('#name').fill('大明有限公司');
  await page.getByLabel('第 1 筆電話').fill('04-2233-4567');
  await page.getByText('新增電話').click();
  await page.getByLabel('第 2 筆電話').fill('000');
  const save = page.getByText('儲存', { exact: true });
  await save.click();
  await expect(page.getByText('請確認電話號碼。')).toBeVisible();
  api({ ...responses(company), 'POST /api/v1/parties': { status: 201, json: company } });
  await page.getByLabel('第 2 筆電話').fill('0912-345-678');
  await save.click();
  await expect(page).toHaveURL('/parties' + query);
  await expect(page.getByText('已儲存')).toBeVisible();
  await expect(page.getByText('等 2 筆', { exact: false })).toBeVisible();
  const edit = page.getByText('編輯', { exact: true });
  await edit.click();
  await page.getByLabel('移除第 1 筆').click();
  api({ ...responses(updated), ['PUT ' + path]: { json: updated } });
  const update = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname === path,
  );
  await save.click();
  expect((await update).postDataJSON().phones).toEqual(['0912-345-678']);
  await expect(page.getByText('0912-345-678', { exact: true })).toBeVisible();
  await edit.click();
  await page.getByText('返回清單').click();
  await expect(page).toHaveURL('/parties' + query);
  await edit.click();
  await page.getByText('刪除', { exact: true }).click();
  api({
    ...session,
    ['DELETE ' + path]: { status: 204, json: undefined },
    'GET /api/v1/parties': { json: { items: [], total: 0, page: 1, pageSize: 20 } },
  });
  await page.getByRole('dialog').getByText('刪除', { exact: true }).click();
  await expect(page.getByText('沒有符合條件的客戶')).toBeVisible();
});

for (const width of [1280, 1440]) {
  test(`party delete blocked at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    const reason = '此客戶仍是幸福大樓的房東，無法刪除。';
    const blocked = {
      ...party,
      allowedActions: ['leasing.party.update'],
      blockedActions: [{ action: 'leasing.party.delete', reason }],
    };
    api({ ...session, ['GET ' + path]: { json: blocked } });
    await page.goto(editPath);
    const button = page.getByRole('button', { name: '刪除' });
    await expect(button).toBeDisabled();
    await button.hover();
    await expect(page.locator('.ant-tooltip-inner')).toHaveText(reason);
    await shot(`party-form-blocked-${width}`);
  });
}

test('unconfirmed party after signing in again', async ({ page, api, shot }) => {
  await page.clock.setFixedTime(new Date('2026-11-01T06:32:00Z'));
  api({ ...session, 'POST /api/v1/parties': problem(503, '伺服器暫時無法回應。', 'internal') });
  await page.goto('/parties/new');
  await page.locator('#name').fill('林小華');
  await page.getByLabel('第 1 筆電話').fill('04-2233-4567');
  await page.getByText('儲存', { exact: true }).click();
  await expect(page.getByText('無法確認是否已新增')).toBeVisible();
  api({
    ...session,
    'POST /api/v1/parties': problem(401, '登入已過期。', 'platform.unauthorized'),
  });
  await page.getByText('重新送出', { exact: true }).click();
  await expect(page).toHaveURL('/login');
  api({ ...session, 'GET /api/v1/users': { json: peoplePage } });
  await page.goto('/');
  await expect(page.getByText('有一筆新增尚未確認結果')).toBeVisible();
  await expect(page.getByText('歐陽陳美玲', { exact: true })).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
  await shot('create-reminder');
});

const identified: Party = {
  ...party,
  identityType: 'passport',
  identityDisplay: 'TES***42',
  allowedActions: [...party.allowedActions, 'leasing.party.view_identity'],
};

for (const data of [party, identified]) {
  const state = data.identityType ? 'switch-type' : 'first-number';
  test('edit party identity ' + state, async ({ page, api, shot }) => {
    api({ ...session, ['GET ' + path]: { json: data } });
    await page.goto(editPath);
    await page.locator('nz-select').click();
    await page.locator('nz-option-item').getByText('身分證字號').click();
    await expect(page.locator('#identityNumber')).toBeVisible();
    await expect(page.locator('.ant-select-dropdown:visible')).toHaveCount(0);
    const alignment = await page.evaluate(() => {
      const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
      const label = box('label[for="identityNumber"].ant-form-item-required');
      const field = box('#identityNumber');
      return {
        labelOffset: label.left - box('label[for="name"]').left,
        fieldOffset: field.left - box('#name').left,
        gap: field.top - label.bottom,
      };
    });
    expect(alignment).toEqual({ labelOffset: 0, fieldOffset: 0, gap: 8 });
    await shot('party-identity-' + state);
  });
}

for (const width of [1280, 1920]) {
  const viewport = { width, height: 900 };
  for (const company of [false, true]) {
    test(`new party identity company=${company} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize(viewport);
      const code = 'leasing.party_identity_required';
      const message = '請填寫證號';
      api({
        ...session,
        'POST /api/v1/parties': problem(422, '資料有誤', code, [
          { field: 'identityNumber', code, message },
        ]),
      });
      await page.goto('/parties/new');
      if (company) await page.getByText('公司', { exact: true }).click();
      await page.locator('#name').fill(company ? '大明有限公司' : '林小華');
      await page.locator('nz-select').click();
      const options = page.locator('nz-option-item');
      await expect(options).toHaveText(
        company ? ['不填寫', '統一編號'] : ['不填寫', '身分證字號', '居留證', '護照'],
      );
      await options.nth(1).click();
      await expect(page.locator('#identityNumber')).toBeVisible();
      await expect(
        page.locator('.ant-select-dropdown:visible,.ant-spin-spinning,.ant-spin-blur'),
      ).toHaveCount(0);
      await shot(`party-identity-${company ? 'company' : 'person'}-${width}`);
      if (!company) {
        await page.getByText('儲存', { exact: true }).click();
        await expect(page.getByText(message)).toBeVisible();
        await shot(`party-identity-error-${width}`);
      }
    });
  }

  for (const readonly of [false, true]) {
    test(`existing party identity readonly=${readonly} at ${width}`, async ({
      page,
      api,
      shot,
    }) => {
      await page.setViewportSize(viewport);
      const data = readonly
        ? { ...identified, allowedActions: ['leasing.party.view_identity'] }
        : identified;
      api({
        ...session,
        ['GET ' + path]: { json: data },
        ['GET ' + path + '/identity-number']: {
          json: { identityNumber: 'TEST0042', allowedActions: [] },
        },
      });
      await page.goto(editPath);
      await expect(page.getByText('TES***42')).toBeVisible();
      await expect(page.locator('.ant-spin-spinning,.ant-spin-blur')).toHaveCount(0);
      const change = page.getByText('變更證號', { exact: true });
      await expect(change).toHaveCount(readonly ? 0 : 1);
      const layout = await page.evaluate(() => {
        const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
        const frame = box('app-page-frame');
        const main = box('main');
        const panel = box('app-form-page app-panel');
        const header = box('app-page-frame .header');
        return {
          header: header.width,
          panel: panel.width,
          field: box('#name').width,
          marginDifference: Math.abs(frame.left - main.left - (main.right - frame.right)),
          headerGap: panel.top - header.bottom,
          overflow: document.documentElement.scrollWidth > window.innerWidth,
        };
      });
      expect(layout).toEqual({
        header: 690,
        panel: 690,
        field: 640,
        marginDifference: 0,
        headerGap: 16,
        overflow: false,
      });
      await shot(`party-identity-${readonly ? 'readonly' : 'masked'}-${width}`);
      if (readonly) return;
      await page.getByText('顯示', { exact: true }).click();
      await expect(page.getByText('TEST0042')).toBeVisible();
      await shot(`party-identity-full-${width}`);
      await change.click();
      await expect(page.locator('#identityNumber')).toHaveValue('');
      await expect(page.getByText('取消變更')).toBeVisible();
      await shot(`party-identity-changing-${width}`);
    });
  }
}

const personalDetails = {
  birthDate: '1990-05-20',
  occupation: '室內設計師',
  registeredAddress: '臺中市西區公益路一段 123 號 5 樓',
};
const emergencyContact = '林小華 0932-456-789（姊姊）';
const detailErrors = [
  { field: 'birthDate', code: 'leasing.party_birth_date_in_future', message: '生日不可晚於今天' },
  { field: 'occupation', code: 'leasing.party_occupation_too_long', message: '職業最多 50 個字' },
  {
    field: 'registeredAddress',
    code: 'leasing.party_registered_address_too_long',
    message: '戶籍地址最多 100 個字',
  },
  {
    field: 'emergencyContact',
    code: 'leasing.party_emergency_contact_too_long',
    message: '緊急聯絡人最多 100 個字',
  },
];

for (const width of [1280, 1920]) {
  for (const state of ['person', 'company', 'errors', 'readonly']) {
    test(`LEASE-028 party details ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 1200 });
      const company = state === 'company';
      const data: Party = {
        ...party,
        ...(company ? { category: 'company' as const, name: '大明有限公司' } : personalDetails),
        emergencyContact,
        allowedActions: state === 'readonly' ? [] : party.allowedActions,
      };
      api({
        ...session,
        ['GET ' + path]: { json: data },
        ['PUT ' + path]: problem(422, '請修正以下欄位。', detailErrors[0].code, detailErrors),
      });
      await page.goto(editPath);
      await expect(page.locator('h2')).toHaveText(['基本資料', '其他資料']);
      await expect(page.locator('#emergencyContact')).toHaveValue(emergencyContact);
      await expect(page.locator('.ant-form-item-extra')).toHaveText(
        '例如：王大明 0912-345-678（父親）',
      );
      for (const { field } of detailErrors) {
        const item = page.locator(`nz-form-item:has(#${field})`);
        if (company && field !== 'emergencyContact') {
          await expect(item).toHaveCount(0);
          continue;
        }
        await expect(item.locator('.ant-form-item-required')).toHaveCount(0);
        if (state === 'readonly') await expect(page.locator('#' + field)).toBeDisabled();
      }
      if (!company) {
        for (const [field, value] of Object.entries(personalDetails)) {
          await expect(page.locator('#' + field)).toHaveValue(value);
        }
        const columns = page.locator('[nz-col]:has(#birthDate), [nz-col]:has(#occupation)');
        const [left, right] = await columns.evaluateAll((nodes) =>
          nodes.map((node) => node.getBoundingClientRect()),
        );
        expect(left.top).toBe(right.top);
        expect(left.width).toBe(right.width);
      }
      if (state === 'errors') {
        await page.getByText('儲存', { exact: true }).click();
        for (const { field, message } of detailErrors) {
          await expect(
            page.locator(`nz-form-item:has(#${field}) .ant-form-item-explain-error`),
          ).toHaveText(message);
        }
      }
      await expect(page.locator('.ant-spin-spinning,.ant-spin-blur')).toHaveCount(0);
      await shot(`party-details-${state}-${width}`);
    });
  }
}

for (const timezoneId of ['UTC', 'Asia/Taipei']) {
  test.describe(`LEASE-028 birthday in ${timezoneId}`, () => {
    test.use({ timezoneId });

    test('types and submits the Taiwan calendar date', async ({ page, api }) => {
      await page.clock.setFixedTime(new Date('2026-10-31T16:30:00Z'));
      api({ ...session, 'POST /api/v1/parties': 'pending' });
      await page.goto('/parties/new');
      await page.locator('#name').fill(party.name);
      const birthday = page.locator('#birthDate');
      await birthday.click();
      await birthday.fill('2026-11-01');
      await birthday.press('Enter');
      await expect(page.locator('.ant-picker-dropdown')).toHaveCount(0);
      await expect(birthday).toHaveValue('2026-11-01');
      await birthday.click();
      await expect(page.locator('td[title="2026-11-02"]')).toHaveClass(/ant-picker-cell-disabled/);
      await birthday.press('Escape');
      await page.locator('#occupation').fill(personalDetails.occupation);
      await page.locator('#registeredAddress').fill(personalDetails.registeredAddress);
      await page.locator('#emergencyContact').fill(emergencyContact);
      await page.getByText('公司', { exact: true }).click();
      await page.getByText('個人', { exact: true }).click();
      await expect(birthday).toHaveValue('2026-11-01');
      const post = page.waitForRequest((request) => request.method() === 'POST');
      await page.getByText('儲存', { exact: true }).click();
      expect((await post).postDataJSON()).toEqual({
        name: party.name,
        category: 'person',
        phones: [],
        ...personalDetails,
        birthDate: '2026-11-01',
        emergencyContact,
      });
    });
  });
}

test('LEASE-028 clears typed birthday and reports rejected future input', async ({ page, api }) => {
  await page.clock.setFixedTime(new Date('2026-11-01T03:00:00Z'));
  api({
    ...session,
    ['GET ' + path]: { json: { ...party, ...personalDetails } },
    ['PUT ' + path]: 'pending',
  });
  await page.goto(editPath);
  const birthday = page.locator('#birthDate');
  const occupation = page.locator('#occupation');
  await expect(birthday).toHaveValue(personalDetails.birthDate);
  await birthday.click();
  const calendar = page.locator('.ant-picker-dropdown');
  await expect(calendar.locator('th')).toHaveCount(7);
  expect(
    (await calendar.locator('th').allTextContents()).map((text) => text.trim()).sort(),
  ).toEqual(Array.from('日一二三四五六').sort());
  await expect(calendar.locator('th[title="週日"]')).toHaveText('日');
  await birthday.fill('2027-01-01');
  await occupation.click();
  await expect(calendar).toHaveCount(0);
  await expect(birthday).toHaveValue('2027-01-01');
  const error = page.locator('nz-form-item:has(#birthDate) .ant-form-item-explain-error');
  await expect(error).toHaveText('生日不可晚於今天');
  await birthday.click();
  await birthday.clear();
  await occupation.click();
  await expect(calendar).toHaveCount(0);
  await expect(error).toHaveCount(0);
  await expect(birthday).toHaveValue('');
  await occupation.clear();
  const put = page.waitForRequest((request) => request.method() === 'PUT');
  await page.getByText('儲存', { exact: true }).click();
  expect((await put).postDataJSON()).toEqual({
    category: 'person',
    name: party.name,
    phones: party.phones,
    registeredAddress: personalDetails.registeredAddress,
  });
});

for (const text of ['1985-01-01', '1985-1-1', '1985/1/1', '19850101']) {
  test(`LEASE-028 first paste and direct save of ${text}`, async ({ page, api }) => {
    api({
      ...session,
      ['GET ' + path]: { json: { ...party, ...personalDetails } },
      ['PUT ' + path]: 'pending',
    });
    await page.goto(editPath);
    const birthday = page.locator('#birthDate');
    await expect(birthday).toHaveValue(personalDetails.birthDate);
    await page.getByRole('button', { name: '新增電話' }).press('Tab');
    await expect(birthday).toBeFocused();
    await birthday.selectText();
    await page.context().grantPermissions(['clipboard-write']);
    await page.evaluate((value) => navigator.clipboard.writeText(value), text);
    await page.keyboard.press('ControlOrMeta+v');
    await birthday.press('Tab');
    await expect(birthday).toHaveValue('1985-01-01');
    await expect(page.locator('.ant-picker-dropdown')).toHaveCount(0);
    await birthday.click();
    await birthday.selectText();
    await birthday.pressSequentially('1990-05-20');
    await birthday.press('Tab');
    await expect(birthday).toHaveValue(personalDetails.birthDate);
    await expect(page.locator('.ant-picker-dropdown')).toHaveCount(0);
    await birthday.click();
    await birthday.selectText();
    await birthday.pressSequentially(text);
    const put = page.waitForRequest((request) => request.method() === 'PUT');
    await page.getByText('儲存', { exact: true }).click();
    expect((await put).postDataJSON().birthDate).toBe('1985-01-01');
    await expect(birthday).toHaveValue('1985-01-01');
  });
}

for (const [text, message] of [
  ['1985-02-30', '生日格式不正確'],
  ['74-01-01', '生日格式不正確'],
  ['2027/1/1', '生日不可晚於今天'],
]) {
  test(`LEASE-028 blocks direct save of ${text} until corrected`, async ({ page, api }) => {
    await page.clock.setFixedTime(new Date('2026-11-01T03:00:00Z'));
    api({ ...session, 'POST /api/v1/parties': 'pending' });
    const posts: unknown[] = [];
    page.on('request', (request) => {
      if (request.method() === 'POST') posts.push(request.postDataJSON());
    });
    await page.goto('/parties/new');
    await page.locator('#name').fill(party.name);
    const birthday = page.locator('#birthDate');
    await birthday.fill(text);
    const save = page.getByText('儲存', { exact: true });
    await save.click();
    const error = page.locator('nz-form-item:has(#birthDate) .ant-form-item-explain-error');
    await expect(error).toHaveText(message);
    expect(posts).toHaveLength(0);
    await birthday.fill('19850101');
    const post = page.waitForRequest((request) => request.method() === 'POST');
    await save.click();
    expect((await post).postDataJSON().birthDate).toBe('1985-01-01');
    expect(posts).toHaveLength(1);
  });
}

test('LEASE-028 never saves the previous birthday after an invalid edit', async ({ page, api }) => {
  api({
    ...session,
    ['GET ' + path]: { json: { ...party, ...personalDetails } },
    ['PUT ' + path]: 'pending',
  });
  const puts: unknown[] = [];
  page.on('request', (request) => {
    if (request.method() === 'PUT') puts.push(request.postDataJSON());
  });
  await page.goto(editPath);
  const birthday = page.locator('#birthDate');
  await expect(birthday).toHaveValue(personalDetails.birthDate);
  await birthday.click();
  await birthday.fill('1985-02-30');
  const save = page.getByText('儲存', { exact: true });
  await save.click();
  const error = page.locator('nz-form-item:has(#birthDate) .ant-form-item-explain-error');
  await expect(error).toHaveText('生日格式不正確');
  await expect(birthday).toHaveValue('1985-02-30');
  expect(puts).toHaveLength(0);
  await birthday.clear();
  await birthday.press('Escape');
  const put = page.waitForRequest((request) => request.method() === 'PUT');
  await save.click();
  expect((await put).postDataJSON()).not.toHaveProperty('birthDate');
  expect(puts).toHaveLength(1);
});
