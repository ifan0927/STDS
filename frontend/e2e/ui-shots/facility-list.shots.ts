import { loggedIn } from './fixtures';
import { expect, test } from './harness';

const cases = [
  { state: 'ready', query: '', waitFor: 'td:has-text("床組")' },
  { state: 'empty', query: '?status=inactive', waitFor: 'text=沒有符合條件的設施' },
  { state: 'loading', query: '?walkthrough=loading', waitFor: '.ant-spin-spinning' },
  { state: 'error', query: '?walkthrough=error', waitFor: '.ant-alert-error' },
  { state: 'forbidden', query: '?walkthrough=forbidden', waitFor: '.ant-result-403' },
];

for (const { state, query, waitFor } of cases) {
  test(`facility list ${state}`, async ({ page, api, shot }) => {
    api(loggedIn);
    await page.goto('/facilities' + query);
    await expect(page.locator(waitFor)).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`facility-list-${state}`);
  });
}
