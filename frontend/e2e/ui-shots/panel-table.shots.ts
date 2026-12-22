import { loggedIn } from './fixtures';
import { expect, test } from './harness';

for (const [state, waitFor] of [
  ['ready', 'td:has-text("王小明")'],
  ['empty', 'text=尚無人員'],
  ['loading', '.ant-spin-spinning'],
  ['error', '.ant-alert-error'],
]) {
  test(`panel table ${state}`, async ({ page, api, shot }) => {
    api(loggedIn);
    await page.goto(`/ui-shots/panel-table/${state}`);
    await expect(page.locator(waitFor)).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`panel-table-${state}`);
  });
}
