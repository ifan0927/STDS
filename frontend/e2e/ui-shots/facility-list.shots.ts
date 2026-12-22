import { facilityPage, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

const cases: readonly { state: string; reply: ApiReply; waitFor: string }[] = [
  { state: 'ready', reply: { json: facilityPage }, waitFor: 'td:has-text("床組")' },
  {
    state: 'empty',
    reply: { json: { ...facilityPage, items: [], total: 0 } },
    waitFor: 'text=沒有符合條件的設施',
  },
  { state: 'loading', reply: 'pending', waitFor: '.ant-spin-spinning' },
  {
    state: 'error',
    reply: problem(500, '無法載入設施清單，請稍後再試。', 'internal'),
    waitFor: '.ant-alert-error',
  },
  { state: 'forbidden', reply: problem(403, '沒有權限', 'forbidden'), waitFor: '.ant-result-403' },
];

for (const { state, reply, waitFor } of cases) {
  test(`facility list ${state}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, 'GET /api/v1/facilities': reply });
    await page.goto('/facilities');
    await expect(page.locator(waitFor)).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`facility-list-${state}`);
  });
}
