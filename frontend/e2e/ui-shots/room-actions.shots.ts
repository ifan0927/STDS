import { adminMe, facilityPage, loggedIn } from './fixtures';
import { expect, test } from './harness';
import { properties } from './property-list-data';

const property = '0193f111-0000-7000-8000-000000000001';
const room = (number: string) => '0193f111-0000-7000-8000-000000000' + number;
const at = (number: string) => `/workbench?property=${property}&room=${room(number)}`;
const edit = (number: string) => `/workbench/rooms/${room(number)}/edit`;
function session(staff = false) {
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
      json: { items: [properties[0]], page: 1, pageSize: 100, total: 1 },
    },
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
    await expect(page.locator('[aria-selected=true]')).toContainText('已停用');
    await expect(page.locator('.ant-message')).toHaveCount(0, { timeout: 10000 });
    await shot(`room-action-inactive-${width}`);
    await button('恢復').click();
    await expect(dialog).toContainText('恢復後可以再出租。');
    await shot(`room-action-restore-${width}`);
    await dialog.getByText('恢復', { exact: true }).click();
    await expect(button('停用')).toBeVisible();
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
