import { loggedIn, people, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

// 新增人員 and 編輯人員 (/users/new, /users/:id/edit), one page.

const editing = people[1];
const editPath = `/api/v1/users/${editing.id}`;

const cases: readonly { state: string; url: string; person?: ApiReply; waitFor: string }[] = [
  { state: 'new', url: '/users/new', waitFor: 'h1:has-text("新增人員")' },
  { state: 'edit', url: `/users/${editing.id}/edit`, person: { json: editing }, waitFor: '#email' },
  {
    state: 'loading',
    url: `/users/${editing.id}/edit`,
    person: 'pending',
    waitFor: '.ant-spin-spinning',
  },
  {
    state: 'not-found',
    url: `/users/${editing.id}/edit`,
    person: problem(404, '找不到此人員', 'platform.user_not_found'),
    waitFor: '.ant-result',
  },
];

for (const { state, url, person, waitFor } of cases) {
  test(`user form ${state}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, ...(person ? { [`GET ${editPath}`]: person } : {}) });
    await page.goto(url);
    await expect(page.locator(waitFor).first()).toBeVisible();
    if (state === 'edit') {
      await expect(page.locator('#email')).toHaveValue(editing.email);
    }
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`user-form-${state}`);
  });
}

// What the form shows after a save the backend did not accept: its messages
// on the fields, its message above the form, and the lock while it is
// unknown whether the person was created.
const saves: readonly { state: string; reply: ApiReply; waitFor: string }[] = [
  {
    state: 'field-errors',
    reply: problem(422, '資料有誤，請修正後再儲存。', 'platform.user_email_domain_not_allowed', [
      {
        field: 'email',
        code: 'platform.user_email_domain_not_allowed',
        message: '只能使用公司網域的 email。',
      },
      { field: 'displayName', code: 'platform.user_name_required', message: '顯示名稱不可空白。' },
    ]),
    waitFor: '.ant-form-item-explain-error',
  },
  {
    state: 'form-error',
    reply: problem(409, '這個 email 已經有人使用。', 'platform.user_email_taken'),
    waitFor: '.ant-alert-error',
  },
  {
    state: 'outcome-unknown',
    reply: problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'),
    waitFor: '.ant-alert-warning',
  },
];

for (const { state, reply, waitFor } of saves) {
  test(`user form ${state}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, 'POST /api/v1/users': reply });
    await page.goto('/users/new');
    await page.locator('#email').fill('lin.yt@gmail.com');
    await page.locator('#displayName').fill(state === 'field-errors' ? ' ' : '林雅婷');
    await page.getByRole('button', { name: '儲存' }).click();
    await expect(page.locator(waitFor).first()).toBeVisible();
    await expect(page.locator('.ant-btn-loading')).toHaveCount(0);
    await shot(`user-form-${state}`);
  });
}

test('user form contract hints', async ({ page, api, shot }) => {
  api(loggedIn);
  await page.goto('/users/new');
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page.getByText('請填寫Email')).toBeVisible();
  await expect(page.getByText('請填寫顯示名稱')).toBeVisible();
  await expect(page.locator('#email')).toBeFocused();
  await shot('user-form-contract-hints');
});
