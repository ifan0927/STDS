import type { PropertyList } from '../../src/app/api/generated/client/model';
import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

const me = {
  ...adminMe,
  allowedActions: [...adminMe.allowedActions, 'leasing.property.list', 'leasing.room.list'],
};
const editable: PropertyList = {
  items: properties.slice(0, 20),
  page: 1,
  pageSize: 20,
  total: properties.length,
};
const ready: PropertyList = {
  ...editable,
  items: editable.items.map((item) => ({ ...item, allowedActions: [] })),
};
const empty: PropertyList = { ...ready, items: [], total: 0 };
const cases: readonly [string, ApiReply, string][] = [
  ['ready', { json: ready }, 'td:has-text("大安花園")'],
  ['actions', { json: editable }, 'td:has-text("大安花園")'],
  ['empty', { json: empty }, 'text=尚無物業'],
  ['no-match', { json: empty }, 'text=沒有符合條件的物業'],
  ['loading', 'pending', '.ant-spin-spinning'],
  ['error', problem(500, '無法載入物業清單，請稍後再試。', 'internal'), '.ant-alert-error'],
  ['forbidden', { json: empty }, '.ant-result-403'],
];

for (const width of [1280, 1440]) {
  for (const [state, reply, waitFor] of cases) {
    test(`property list ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      const user =
        state === 'actions'
          ? { ...me, allowedActions: [...me.allowedActions, 'leasing.property.create'] }
          : me;
      api(
        state === 'forbidden'
          ? loggedIn
          : { ...loggedIn, 'GET /api/v1/me': { json: user }, 'GET /api/v1/properties': reply },
      );
      await page.goto('/properties');
      if (state === 'no-match') {
        await page.getByText('已結束代管', { exact: true }).click();
      }
      await expect(page.locator(waitFor)).toBeVisible();
      if (state !== 'loading') {
        await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
      }
      if (state === 'ready') {
        await expect(page.locator('[pageActions], tbody button')).toHaveCount(0);
        await expect(page.locator('th')).toHaveCount(4);
      }
      if (state === 'actions') {
        await expect(page.getByRole('button', { name: '新增物業' })).toBeVisible();
        const dimensions = await page.evaluate(() => {
          const box = (selector: string) =>
            document.querySelector(selector)!.getBoundingClientRect();
          return {
            gap: box('nz-table').top - box('[listFilters]').bottom,
            widths: Array.from(
              document.querySelectorAll('th'),
              (th) => th.getBoundingClientRect().width,
            ),
            rows: Array.from(document.querySelectorAll('tbody tr'), (row) => ({
              height: row.getBoundingClientRect().height,
              editable: !!row.querySelector('button'),
            })),
          };
        });
        expect(dimensions.gap).toBe(16);
        expect(dimensions.widths).toEqual([320, width - 978, 176, 112, 72]);
        expect(dimensions.rows).toHaveLength(20);
        for (const [index, row] of dimensions.rows.entries()) {
          // A small button is one pixel taller than a single status tag.
          const editable = index !== 1 && index !== 3;
          expect(row).toEqual({ editable, height: editable ? 49 : 48 });
        }
      }
      await shot(`property-list-${state}-${width}`);
    });
  }
}
