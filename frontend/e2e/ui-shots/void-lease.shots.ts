import type { Room } from '../../src/app/api/generated/client/model';
import { collectionLease } from './collection-data';
import { adminMe, loggedIn, problem, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: [
    'leasing.property.list',
    'leasing.room.list',
    'leasing.room.view',
    'leasing.lease.create',
    'leasing.lease.void',
  ],
};
const action = 'leasing.lease.void';
const reason = '還有未作廢的租金收款，不能作廢租約。';

for (const state of ['menu', 'blocked', 'dialog', 'field', 'rejected', 'unknown']) {
  test('void lease ' + state, async ({ page, api, shot }) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    const lease = collectionLease();
    if (state === 'blocked') lease.blockedActions = [{ action, reason }];
    else lease.allowedActions = [action];
    const path = '/api/v1/leases/' + lease.id;
    const required = '請填寫作廢原因';
    api({
      ...loggedIn,
      ...tabReplies,
      'GET /api/v1/me': { json: me },
      ['GET ' + path]: { json: lease },
      ['POST ' + path + '/void']:
        state === 'field'
          ? problem(422, required, 'validation', [
              { field: 'reason', message: required, code: 'required' },
            ])
          : state === 'unknown'
            ? problem(500, '暫時無法處理', 'internal')
            : problem(409, reason, 'leasing.lease_blocked'),
    });
    await page.goto('/workbench?room=' + lease.room.id);
    await expect(page.locator('app-collection-panel')).toBeVisible();
    await page.getByRole('button', { name: '租約操作' }).click();
    const item = page.getByRole('menuitem', { name: /作廢租約/ });
    await expect(item).toBeVisible();
    if (state === 'blocked') {
      await page.keyboard.press('Tab');
      await expect(item).toBeFocused();
      await expect(item).toContainText(reason);
    } else if (state !== 'menu') {
      await item.click();
      const dialog = page.getByRole('dialog');
      await expect(dialog).toBeVisible();
      await expect(page.locator('.ant-dropdown [nz-menu-item]')).toHaveCount(0);
      await expect(dialog.locator('.ant-modal')).toHaveCSS('width', '520px');
      if (state !== 'dialog') {
        if (state !== 'field') await dialog.getByRole('textbox').fill('房號選錯');
        await dialog.getByRole('button', { name: '作廢', exact: true }).click();
        await expect(
          dialog
            .getByText(state === 'field' ? required : state === 'unknown' ? /請再按/ : reason)
            .first(),
        ).toBeVisible();
      }
    }
    await shot('workbench-void-lease-' + state);
  });
}

test('voided lease in a vacant room', async ({ page, api, shot }) => {
  const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
  const { room } = json.items.find((item) => item.room.number === 'A10')!;
  const key = 'GET /api/v1/rooms/' + room.id;
  const replies: Record<string, unknown> = tabReplies;
  const detail = (replies[key] as { json: Room }).json;
  const voidedLeases = [
    {
      tenantName: '王小明',
      startDate: '2026-12-25',
      endDate: '2027-12-24',
      voidedByName: '林雅琪',
      voidedAt: '2026-12-24T02:12:00Z',
      reason: '房號選錯',
    },
  ];
  api({
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/me': { json: me },
    [key]: { json: { ...detail, voidedLeases } },
  });
  await page.goto('/workbench?tab=lease&room=' + room.id);
  await expect(page.getByText(/林雅琪 於 2026-12-24 10:12 作廢/)).toBeVisible();
  await shot('workbench-void-lease-history');
});
