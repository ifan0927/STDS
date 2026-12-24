import { adminMe, loggedIn } from './fixtures';
import { expect, test } from './harness';

const forbiddenMe = {
  ...adminMe,
  allowedActions: adminMe.allowedActions.filter((action) => action !== 'leasing.facility.list'),
};

const cases = [
  ['ready', '/parties', 'td:has-text("等 5 筆")'],
  ['empty', '/ui-shots/parties/empty', 'text=尚無客戶'],
  ['no-match', '/parties', 'text=沒有符合條件的客戶'],
  ['loading', '/ui-shots/parties/loading', '.ant-spin-spinning'],
  ['error', '/ui-shots/parties/error', '.ant-alert-error'],
  ['forbidden', '/parties', '.ant-result-403'],
] as const;

for (const [state, path, waitFor] of cases) {
  test(`party list ${state}`, async ({ page, api, shot }) => {
    api(
      state === 'forbidden' ? { ...loggedIn, 'GET /api/v1/me': { json: forbiddenMe } } : loggedIn,
    );
    await page.goto(path);
    if (state === 'no-match') {
      await page.getByRole('searchbox').fill('遠山');
      await page.getByRole('searchbox').press('Enter');
    }
    await expect(page.locator(waitFor)).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`party-list-${state}`);
  });
}
