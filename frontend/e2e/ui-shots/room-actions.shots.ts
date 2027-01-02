import type {
  Room,
  RoomListItem,
  PropertyListItem,
} from '../../src/app/api/generated/client/model';
import { workbenchPage, adminMe, facilityPage, loggedIn, problem } from './fixtures';
import { expect, test } from './harness';
import { properties } from './property-list-data';

const property = '0193f111-0000-7000-8000-000000000001';
const room = (number: string) => '0193f111-0000-7000-8000-000000000' + number;
const at = (number: string) => `/workbench?property=${property}&room=${room(number)}`;
const edit = (number: string) => `/workbench/rooms/${room(number)}/edit`;
const ended: PropertyListItem = {
  ...properties[0],
  id: property,
  displayName: '山景大樓',
  status: 'ended',
  allowedActions: [],
  blockedActions: [{ action: 'leasing.room.create', reason: '此物業已結束代管，不能新增房間' }],
};
const roomsUrl = '/api/v1/rooms/';
function session(staff = false) {
  const update = 'leasing.room.update';
  const remove = 'leasing.room.delete';
  const deactivate = 'leasing.room.deactivate';
  const items = ['203', '204', '205'].map((number): RoomListItem => ({
    id: room(number),
    number,
    propertyId: property,
    propertyDisplayName: ended.displayName,
    floor: '2 樓',
    areaHundredths: 825,
    status: 'rentable',
    type: 'suite',
    allowedActions:
      number === '204' ? [update] : staff ? [update, deactivate] : [update, deactivate, remove],
    blockedActions:
      number === '204'
        ? [
            { action: deactivate, reason: '此房間有租約，不能停用' },
            ...(staff ? [] : [{ action: remove, reason: '已有租約或抄表紀錄，不能刪除' }]),
          ]
        : [],
  }));
  const rooms = items.map((item): Room => ({
    ...item,
    note: '',
    hasMeter: true,
    voidedLeases: [],
    facilities: [],
    rents: [{ cycle: 'monthly', monthlyRent: 8500, billingHalfMonths: 2, amountDue: 8500 }],
  }));
  const inactive: Room = {
    ...rooms[0],
    status: 'inactive',
    allowedActions: [update, 'leasing.room.restore', remove],
  };

  const me = {
    ...adminMe,
    roles: staff ? ['leasing_staff'] : ['admin'],
    displayName: staff ? '陳租賃' : adminMe.displayName,
    allowedActions: [
      'leasing.property.list',
      'leasing.room.list',
      'leasing.room.view',
      'leasing.room.update',
      'leasing.room.create',
    ],
  };
  return {
    ...loggedIn,
    'GET /api/v1/me': { json: me },
    'GET /api/v1/properties': {
      json: { items: [ended], page: 1, pageSize: 100, total: 1 },
    },
    'GET /api/v1/workbench-rows': { json: workbenchPage(items) },
    ...Object.fromEntries(rooms.map((item) => ['GET ' + roomsUrl + item.id, { json: item }])),
    ['POST ' + roomsUrl + room('203') + '/deactivate']: { json: inactive },
    ['POST ' + roomsUrl + room('203') + '/restore']: { json: rooms[0] },
    ['POST ' + roomsUrl + room('205') + '/deactivate']: problem(
      500,
      '暫時無法操作房間，請稍後再試。',
      'internal',
    ),
    'GET /api/v1/facilities': { json: facilityPage },
  };
}

for (const width of [1280, 1920]) {
  test(`room status and ended management at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api(session());
    await page.goto(at('203'));
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const dialog = page.getByRole('dialog');
    await expect(button('停用')).toBeVisible();
    await shot(`room-action-rentable-${width}`);
    await button('停用').click();
    await expect(dialog).toContainText('停用後不能再建立新租約');
    await shot(`room-action-deactivate-${width}`);
    await dialog.getByText('停用', { exact: true }).click();
    await expect(button('恢復')).toBeVisible();
    await expect(page.locator('[role=option][aria-selected=true]')).toContainText('已停用');
    await expect(page.locator('.ant-message')).toHaveCount(0, { timeout: 10000 });
    await shot(`room-action-inactive-${width}`);
    await button('恢復').click();
    await expect(dialog).toContainText('恢復後可以再出租。');
    await shot(`room-action-restore-${width}`);
    await dialog.getByText('恢復', { exact: true }).click();
    await expect(button('停用')).toBeVisible();
    await page.goto(at('204'));
    await expect(button('停用')).toBeDisabled();
    await button('停用').hover();
    await expect(page.locator('.ant-tooltip-inner')).toHaveText('此房間有租約，不能停用');
    await shot(`room-action-deactivate-blocked-${width}`);
    await page.goto(at('205'));
    const create = button('新增房間');
    await expect(create).toBeDisabled();
    await create.focus();
    await expect(page.locator('.ant-tooltip-inner')).toHaveText('此物業已結束代管，不能新增房間');
    await shot(`room-action-ended-${width}`);
    await button('停用').click();
    await dialog.getByText('停用', { exact: true }).click();
    await expect(page.getByText('暫時無法操作房間，請稍後再試。')).toBeVisible();
    await shot(`room-action-error-${width}`);
  });

  test(`room deletion at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api(session());
    await page.goto(edit('203'));
    const remove = page.getByRole('button', { name: '刪除' });
    await remove.click();
    await expect(page.getByRole('dialog')).toContainText('刪除後無法復原。');
    await shot(`room-action-delete-${width}`);
    await page.goto(edit('204'));
    await expect(remove).toBeDisabled();
    await remove.hover();
    await expect(page.locator('.ant-tooltip-inner')).toHaveText('已有租約或抄表紀錄，不能刪除');
    await shot(`room-action-blocked-${width}`);
    api(session(true));
    await page.reload();
    await expect(page.locator('#number')).toHaveValue('204');
    await expect(remove).toHaveCount(0);
    await shot(`room-action-staff-${width}`, { fullPage: true });
  });
}
