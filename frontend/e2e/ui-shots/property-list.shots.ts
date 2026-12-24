import { adminMe, loggedIn } from './fixtures';
import { expect, test } from './harness';

const me = { ...adminMe, allowedActions: [...adminMe.allowedActions, 'leasing.party.list'] };
const cases = [
  ['ready', '/properties', 'td:has-text("大安花園")'],
  ['empty', '/ui-shots/properties/empty', 'text=尚無物業'],
  ['no-match', '/ui-shots/properties/empty', 'text=沒有符合條件的物業'],
  ['loading', '/ui-shots/properties/loading', '.ant-spin-spinning'],
  ['error', '/ui-shots/properties/error', '.ant-alert-error'],
  ['forbidden', '/properties', '.ant-result-403'],
] as const;

for (const width of [1280, 1440]) {
  for (const [state, path, waitFor] of cases) {
    test(`property list ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api(state === 'forbidden' ? loggedIn : { ...loggedIn, 'GET /api/v1/me': { json: me } });
      await page.goto(path);
      if (state === 'no-match') {
        await page.getByText('已結束代管', { exact: true }).click();
      }
      await expect(page.locator(waitFor)).toBeVisible();
      if (state !== 'loading') {
        await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
      }
      if (state === 'ready') {
        const dimensions = await page.evaluate(() => {
          const box = (selector: string) =>
            document.querySelector(selector)!.getBoundingClientRect();
          return {
            gap: box('nz-table').top - box('[listFilters]').bottom,
            widths: Array.from(
              document.querySelectorAll('th'),
              (th) => th.getBoundingClientRect().width,
            ),
            heights: [
              ...new Set(
                Array.from(
                  document.querySelectorAll('tbody tr'),
                  (row) => row.getBoundingClientRect().height,
                ),
              ),
            ],
          };
        });
        expect(dimensions.gap).toBe(16);
        expect(dimensions.widths).toEqual([320, width - 978, 176, 112, 72]);
        expect(dimensions.heights).toEqual([49]);
      }
      await shot(`property-list-${state}-${width}`);
    });
  }
}
