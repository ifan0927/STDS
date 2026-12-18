import { loggedIn, noPeople, peoplePage, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

// 人員管理 (/users) in each state the list template shows.

const cases: readonly { state: string; users: ApiReply; waitFor: string }[] = [
  { state: 'ready', users: { json: peoplePage }, waitFor: 'td:has-text("歐陽陳美玲")' },
  { state: 'empty', users: { json: noPeople }, waitFor: 'text=沒有符合條件的人員' },
  {
    state: 'error',
    users: problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'),
    waitFor: '.ant-alert-error',
  },
  { state: 'loading', users: 'pending', waitFor: '.ant-spin-spinning' },
];

for (const { state, users, waitFor } of cases) {
  test(`people list ${state}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, 'GET /api/v1/users': users });
    await page.goto('/users');
    // Wait for what the state shows, and for no loading overlay; never a fixed delay.
    await expect(page.locator(waitFor).first()).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`people-list-${state}`);
  });
}

// The two things a row action shows: the question before it, and the
// backend's message when it fails.
const target = peoplePage.items[0];

test('people list confirm', async ({ page, api, shot }) => {
  api({ ...loggedIn, 'GET /api/v1/users': { json: peoplePage } });
  await page.goto('/users');
  await page
    .locator('tbody tr', { hasText: target.email })
    .getByRole('button', { name: '停用' })
    .click();
  await expect(page.getByRole('dialog').getByRole('button', { name: '停用' })).toBeVisible();
  await shot('people-list-confirm');
});

test('people list action failed', async ({ page, api, shot }) => {
  api({
    ...loggedIn,
    'GET /api/v1/users': { json: peoplePage },
    [`POST /api/v1/users/${target.id}/deactivate`]: problem(
      409,
      '無法停用最後一位系統管理員。',
      'platform.user_last_admin',
    ),
  });
  await page.goto('/users');
  await page
    .locator('tbody tr', { hasText: target.email })
    .getByRole('button', { name: '停用' })
    .click();
  await page.getByRole('dialog').getByRole('button', { name: '停用' }).click();
  await expect(page.locator('.ant-message-error')).toBeVisible();
  await shot('people-list-action-failed');
});
