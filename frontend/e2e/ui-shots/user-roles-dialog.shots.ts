import { loggedIn, peoplePage, problem } from './fixtures';
import { expect, test, type ApiMap, type ApiReply } from './harness';

// 指派角色, the dialog form opened from a row of 人員管理 (/users).

const target = peoplePage.items[0];
const personPath = `GET /api/v1/users/${target.id}`;
const assignPath = `PUT /api/v1/users/${target.id}/roles`;
const list = { ...loggedIn, 'GET /api/v1/users': { json: peoplePage } } satisfies ApiMap;

const cases: readonly {
  state: string;
  /** The person the dialog loads afresh; the row's person by default. */
  person?: ApiReply;
  roles?: ApiReply;
  save?: ApiReply;
  waitFor: string;
}[] = [
  { state: 'ready', waitFor: '.ant-modal input[type="checkbox"]' },
  { state: 'loading', roles: 'pending', waitFor: '.ant-modal .ant-spin-spinning' },
  {
    state: 'roles-error',
    roles: problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'),
    waitFor: '.ant-modal .ant-alert-error',
  },
  {
    state: 'not-found',
    person: problem(404, '找不到此人員', 'platform.user_not_found'),
    waitFor: '.ant-modal .ant-result',
  },
  {
    state: 'field-error',
    save: problem(422, '資料有誤，請修正後再儲存。', 'platform.role_unknown', [
      { field: 'roles', code: 'platform.role_unknown', message: '沒有這個角色' },
    ]),
    waitFor: '.ant-modal .ant-form-item-explain-error',
  },
  {
    state: 'form-error',
    save: problem(409, '系統至少需要一位有效的管理員', 'platform.last_admin'),
    waitFor: '.ant-modal .ant-alert-error',
  },
];

for (const { state, person, roles, save, waitFor } of cases) {
  test(`user roles dialog ${state}`, async ({ page, api, shot }) => {
    api(list);
    await page.goto('/users');
    const row = page.locator('tbody tr', { hasText: target.email });
    await expect(row).toBeVisible();
    // What the dialog itself asks for: the person, its role list, and the save.
    api({
      ...list,
      [personPath]: person ?? { json: target },
      ...(roles ? { 'GET /api/v1/roles': roles } : {}),
      ...(save ? { [assignPath]: save } : {}),
    });
    await row.getByRole('button', { name: '角色' }).click();
    const dialog = page.getByRole('dialog');
    if (save) {
      await dialog.getByRole('checkbox', { name: '代書員工' }).check();
      await dialog.getByRole('button', { name: '儲存' }).click();
    }
    // Wait for what the state shows, and for no loading button; never a fixed delay.
    await expect(page.locator(waitFor).first()).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-btn-loading, .ant-spin-spinning')).toHaveCount(0);
    }
    await shot(`user-roles-dialog-${state}`);
  });
}
