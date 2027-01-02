import type { Room } from '../../src/app/api/generated/client/model';
import { workbenchPage, adminMe, facilityPage, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

const devices = facilityPage.items.filter(
  (item) => item.category === 'room' && item.status === 'active',
);
const facilities = { json: { ...facilityPage, items: devices, total: devices.length } };
const hill = properties[2];
const items = [hill, properties[3]].map((property) => ({
  ...property,
  allowedActions: [...property.allowedActions, 'leasing.room.create'],
}));
const list = { items, total: items.length, page: 1, pageSize: 100 };
const reader = {
  ...adminMe,
  allowedActions: [...adminMe.allowedActions, 'leasing.room.list', 'leasing.property.list'],
};
const me = { ...reader, allowedActions: [...reader.allowedActions, 'leasing.room.create'] };
const readOnly = { ...loggedIn, 'GET /api/v1/me': { json: reader } };
function room(n: number, number: string, type: Room['type'] = 'suite'): Room {
  const halves = type === 'parking' ? 23 : 24;
  return {
    id: '0193f0b0-0000-7000-8000-' + String(n).padStart(12, '0'),
    propertyId: hill.id,
    propertyDisplayName: hill.displayName,
    number,
    type,
    floor: '',
    status: 'rentable',
    rents: [
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: halves, amountDue: 4000 * halves },
    ],
    hasMeter: type !== 'parking',
    voidedLeases: [],
    facilities: [],
    note: '',
    allowedActions: [],
    blockedActions: [],
  };
}
const initial = Array.from({ length: 50 }, (_, i) => room(i, String(101 + i)));
const suite = room(51, '601');
const parking = room(52, '車位3', 'parking');
const last = room(53, '602');
const duplicate = '這個物業已有相同的房號';
const code = 'leasing.room_number_taken';
const path = '/workbench/rooms/new';
const selected = '?property=' + hill.id;

for (const width of [1280, 1920]) {
  for (const [state, selector] of [
    ['loading', '.ant-spin-spinning'],
    ['error', '.ant-alert-error'],
    ['forbidden', '.ant-result-403'],
    ['new', 'app-rent-input'],
    ['no-facilities', 'text=沒有可勾選的設備'],
  ]) {
    test(`room form ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 1000 });
      api(
        state === 'forbidden'
          ? readOnly
          : {
              ...loggedIn,
              'GET /api/v1/me': { json: me },
              'GET /api/v1/facilities':
                state === 'no-facilities'
                  ? { json: { ...facilityPage, items: [], total: 0 } }
                  : facilities,
              'GET /api/v1/properties':
                state === 'loading'
                  ? 'pending'
                  : state === 'error'
                    ? problem(500, '無法載入物業清單，請稍後再試。', 'internal')
                    : { json: list },
            },
      );
      if (state === 'forbidden') {
        api({
          ...readOnly,
          'GET /api/v1/properties': { json: list },
          'GET /api/v1/workbench-rows': { json: workbenchPage(initial) },
        });
        await page.goto('/workbench');
        await expect(page.locator('app-selectable-list [role=option]')).toHaveCount(50);
        await expect(page.locator('[pageActions]')).toHaveCount(0);
        api(readOnly);
      }
      await page.goto(path);
      await expect(page.locator(selector).first()).toBeVisible();
      await expect(page).toHaveURL(path);
      await shot(`room-form-${state}-${width}`, { fullPage: true });
    });
  }
  test(`LEASE-051 no meter below room type at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 1000 });
    api({
      ...loggedIn,
      'GET /api/v1/me': { json: me },
      'GET /api/v1/properties': { json: list },
      'GET /api/v1/facilities': facilities,
    });
    await page.goto(path + selected);
    const type = page.locator('nz-select[formControlName=type]');
    await type.click();
    await page.locator('nz-option-item').getByText('車位', { exact: true }).click();
    const checkbox = page.getByRole('checkbox', { name: '未設電表' });
    await expect(checkbox).toBeChecked();
    await expect(page.getByText('不列入電表抄錄，不收取電費', { exact: true })).toBeVisible();
    const typeBox = (await type.boundingBox())!;
    const label = (await page.getByText('未設電表', { exact: true }).boundingBox())!;
    expect(label.y).toBeGreaterThanOrEqual(typeBox.y + typeBox.height);
    expect(label.y + label.height).toBeLessThanOrEqual(
      (await page.locator('#floor').boundingBox())!.y,
    );
    await shot(`room-form-no-meter-${width}`, { fullPage: true });
  });
  test(`room creation at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 1000 });
    function respond(added: Room[], post?: ApiReply) {
      const items = [...initial, ...added];
      api({
        ...loggedIn,
        'GET /api/v1/me': { json: me },
        'GET /api/v1/properties': { json: list },
        'GET /api/v1/facilities': facilities,
        'GET /api/v1/workbench-rows': { json: workbenchPage(items) },
        ...Object.fromEntries(
          added.map((item) => ['GET /api/v1/rooms/' + item.id, { json: item }]),
        ),
        'POST /api/v1/rooms': post ?? { status: 201, json: added.at(-1) },
      });
    }
    respond([]);
    await page.goto('/workbench' + selected);
    const rows = page.locator('app-selectable-list [role=option]');
    await expect(rows).toHaveCount(50);
    const add = page.locator('[pageActions]');
    await shot(`room-form-entry-${width}`);
    await add.click();
    await expect(page).toHaveURL(path + selected);
    await expect(page.locator('nz-select').first()).toContainText(hill.displayName);
    await expect(page.locator('.ant-menu-item-selected')).toContainText('物業工作台');
    const capture = async (state: string) => {
      await expect(page.locator('.ant-message-notice')).toHaveCount(0);
      await page.evaluate(() => window.scrollTo(0, 0));
      await shot(`room-form-${state}-${width}`, { fullPage: true });
    };
    const dimensions = await page.evaluate(() => {
      const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
      const panel = box('app-form-page app-panel');
      const header = box('app-page-frame > .header');
      const content = box('nz-content');
      return {
        width: panel.width,
        header: header.width,
        centered: panel.left - content.left === content.right - panel.right,
        gutter: box('nz-select[formControlName=type]').left - box('#number').right,
        areaGutter: box('#areaHundredths').left - box('#floor').right,
        overflow: document.documentElement.scrollWidth - innerWidth,
      };
    });
    expect(dimensions).toEqual({
      width: 690,
      header: 690,
      centered: true,
      gutter: 24,
      areaGutter: 24,
      overflow: 0,
    });
    await capture('property');
    const number = page.locator('#number');
    const rent = page.getByLabel('年繳月租金', { exact: true });
    const months = page.getByLabel('年繳計費月數', { exact: true });
    const save = page.getByRole('button', { name: '儲存' });
    async function fill(value: string, type: string) {
      await number.fill(value);
      await page.locator('nz-select').last().click();
      await page.locator('nz-option-item').getByText(type, { exact: true }).click();
      await rent.fill('8000');
    }
    const chosen = page.locator('app-selectable-list [role=option][aria-selected=true]');
    await fill('601', '套房');
    await page.locator('#floor').fill('6');
    const area = page.locator('#areaHundredths');
    await area.fill('8.255');
    await page.getByText('冷氣', { exact: true }).click();
    await page.getByText('書桌', { exact: true }).click();
    await page.locator('#note').fill('靠中庭，附陽台。\n冷氣遙控器放在書桌抽屜。');
    await save.click();
    await expect(area).toBeFocused();
    await expect(page.getByText('坪數須為大於 0 的數字，最多兩位小數')).toBeVisible();
    await capture('area-error');
    await area.fill('8.25');
    await area.blur();
    await expect(page.getByText('坪數須為大於 0 的數字，最多兩位小數')).toHaveCount(0);
    await capture('filled');
    respond([suite]);
    await save.click();
    await expect(chosen).toHaveText('601 空房');
    await expect(chosen).toBeInViewport({ ratio: 1 });
    await add.click();
    await fill('101', '車位');
    await months.fill('11.5');
    await rent.fill('8001');
    await save.click();
    await expect(page.getByText('每期應繳須為整數元')).toBeVisible();
    await capture('fractional');
    await rent.fill('8000');
    await expect(page.getByText('$92,000')).toBeVisible();
    respond(
      [suite],
      problem(409, duplicate, code, [{ field: 'number', code, message: duplicate }]),
    );
    await save.click();
    await expect(
      page.locator('nz-form-item').filter({ has: number }).getByText(duplicate),
    ).toBeVisible();
    await capture('field-errors');
    await number.fill('車位3');
    respond([suite, parking]);
    await save.click();
    await expect(chosen).toHaveText('車位3 空房');
    await expect(page.getByText('$92,000')).toBeVisible();
    await page.locator('nz-select').click();
    await page.locator('nz-option-item').getByText('全部物業').click();
    await expect(page).toHaveURL(`/workbench?room=${parking.id}`);
    await add.click();
    await page.locator('nz-select').first().click();
    await page.locator('nz-option-item').getByText(hill.displayName).click();
    await fill('602', '套房');
    respond([suite, parking], problem(503, '系統暫時無法處理您的要求。', 'internal'));
    await save.click();
    await expect(page.locator('.ant-alert-warning')).toBeVisible();
    await capture('outcome-unknown');
    respond([suite, parking, last]);
    await page.locator('.ant-alert button').click();
    await expect(chosen).toHaveText('602 空房');
    await expect(page).toHaveURL(/\/workbench\?room=/);
    await expect(rows).toHaveCount(53);
    await page.reload();
    await expect(rows).toHaveCount(53);
    await expect(chosen).toHaveText('602 空房');
  });
}

for (const state of ['field', 'form']) {
  test(`room save from the bottom reveals the ${state} error at 1280x720`, async ({
    page,
    api,
    shot,
  }) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    const refusal = '您沒有新增房間的權限。';
    api({
      ...loggedIn,
      'GET /api/v1/me': { json: me },
      'GET /api/v1/properties': { json: list },
      'GET /api/v1/facilities': facilities,
      'POST /api/v1/rooms':
        state === 'field'
          ? problem(409, duplicate, code, [{ field: 'number', code, message: duplicate }])
          : problem(403, refusal, 'platform.forbidden'),
    });
    await page.goto(path + selected);
    const number = page.locator('#number');
    await number.fill('101');
    await page.locator('nz-select').last().click();
    await page.locator('nz-option-item').getByText('套房', { exact: true }).click();
    await page.getByLabel('年繳月租金', { exact: true }).fill('8000');
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    const save = page.getByRole('button', { name: '儲存' });
    await expect(save).toBeInViewport({ ratio: 1 });
    await expect(number).not.toBeInViewport();
    await save.click();
    await expect(save).toBeEnabled();
    const message = page.getByText(state === 'field' ? duplicate : refusal, { exact: true });
    await expect(message).toBeInViewport({ ratio: 1 });
    if (state === 'field') await expect(number).toBeFocused();
    await shot(`room-form-${state}-from-bottom-1280`);
  });
}
