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
