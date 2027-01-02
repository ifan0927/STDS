import type { Room } from '../../src/app/api/generated/client/model';
import { adminMe, facilityPage, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

const property = properties[2];
const items = facilityPage.items.filter((item) => item.category === 'room');
const room: Room = {
  id: '0193f0b0-0000-7000-8000-000000000051',
  propertyId: property.id,
  propertyDisplayName: property.displayName,
  number: '203',
  type: 'suite',
  status: 'inactive',
  floor: '2 樓',
  areaHundredths: 825,
  rents: [
    { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23, amountDue: 92000 },
    { cycle: 'monthly', monthlyRent: 8500, billingHalfMonths: 2, amountDue: 8500 },
  ],
  hasMeter: true,
  voidedLeases: [],
  facilities: [items[0]],
  note: '窗戶朝東。\n交屋前請確認冷氣遙控器。',
  allowedActions: ['leasing.room.update'],
  blockedActions: [],
};
const cases: readonly [string, ApiReply, string][] = [
  ['ready', { json: room }, 'app-room-form form button[type=submit]'],
  ['read-only', { json: { ...room, allowedActions: [] } }, '#number:disabled'],
  ['inactive', { json: { ...room, facilities: [items[0], items[3]] } }, 'text=椅子（已停用）'],
  ['loading', 'pending', '.ant-spin-spinning'],
  ['error', problem(500, '無法載入房間，請稍後再試。', 'internal'), '.ant-alert-error'],
  ['not-found', problem(404, '找不到此房間', 'leasing.room_not_found'), '.ant-result-404'],
  ['invalid-id', 'pending', 'text=網址中的房間識別碼不正確。'],
  ['forbidden', 'pending', '.ant-result-403'],
];
for (const [state, reply, selector] of cases) {
  test('room edit ' + state, async ({ page, api, shot }) => {
    const me = {
      ...adminMe,
      allowedActions: [...adminMe.allowedActions, 'leasing.room.list', 'leasing.room.view'],
    };
    api(
      state === 'forbidden'
        ? loggedIn
        : {
            ...loggedIn,
            'GET /api/v1/me': { json: me },
            'GET /api/v1/facilities': { json: { ...facilityPage, items, total: items.length } },
            ['GET /api/v1/rooms/' + room.id]: reply,
          },
    );
    const id = state === 'invalid-id' ? 'bad' : room.id;
    const path = '/workbench/rooms/' + id + '/edit';
    await page.goto(path);
    await expect(page.locator(selector)).toBeVisible();
    await expect(page).toHaveURL('https://stds.test' + path);
    if (state !== 'loading') await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
    await shot('room-edit-' + state, { fullPage: true });
  });
}
