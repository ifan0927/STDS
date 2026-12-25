import type { PropertyList } from '../../src/app/api/generated/client/model';
import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

// The walkthrough gives rooms by place in this list: the first 50, the second
// none, the others the mixed set. The second and the last ended management.
const [fifty, none, mixed, ended] = [0, 1, 2, 4].map((i) => properties[i]);
const list: PropertyList = { items: [fifty, none, mixed, ended], page: 1, pageSize: 100, total: 4 };
const me = { ...adminMe, allowedActions: [...adminMe.allowedActions, 'leasing.property.list'] };
const room = (place: number, index: number) =>
  `0193f0b0-0000-7000-8000-${String(place).padStart(4, '0')}${String(index).padStart(8, '0')}`;
const at = (id: string, roomId?: string) =>
  `/workbench?property=${id}` + (roomId ? `&room=${roomId}` : '');

const cases: readonly [string, string, ApiReply, string][] = [
  ['no-property', '/workbench', { json: list }, 'text=請先選擇物業'],
  ['property', at(mixed.id), { json: list }, '[role=option]:has-text("2F-10")'],
  ['room', at(mixed.id, room(2, 3)), { json: list }, '.ant-descriptions'],
  ['fifty', at(fifty.id, room(0, 44)), { json: list }, '.ant-descriptions'],
  ['no-rooms', at(none.id), { json: list }, 'text=尚無房間'],
  ['parking', at(ended.id, room(3, 7)), { json: list }, '.ant-descriptions'],
  ['loading', at(mixed.id, room(2, 3)), 'pending', '.ant-spin-spinning'],
  [
    'error',
    at(mixed.id),
    problem(500, '無法載入物業清單，請稍後再試。', 'internal'),
    '.ant-alert-error',
  ],
  ['room-not-found', at(mixed.id, room(2, 99)), { json: list }, 'text=找不到此房間'],
  ['property-not-found', at('not-an-id'), { json: list }, 'text=找不到此物業'],
  ['forbidden', at(mixed.id), { json: list }, '.ant-result-403'],
];

for (const width of [1280, 1440, 1920]) {
  for (const [state, url, reply, waitFor] of cases) {
    test(`property workbench ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api(
        state === 'forbidden'
          ? loggedIn
          : { ...loggedIn, 'GET /api/v1/me': { json: me }, 'GET /api/v1/properties': reply },
      );
      await page.goto(url);
      await expect(page.locator(waitFor).first()).toBeVisible();
      if (state !== 'loading') {
        await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      }
      if (state === 'fifty') {
        await expect(page.locator('app-selectable-list [role=option]')).toHaveCount(50);
        const layout = await page.evaluate(() => {
          const root = document.scrollingElement!;
          const box = (selector: string) =>
            document.querySelector(selector)!.getBoundingClientRect();
          const list = box('[role=listbox]');
          const selected = box('[aria-selected=true]');
          return {
            overflow: root.scrollHeight - root.clientHeight,
            selectedInList: selected.top >= list.top && selected.bottom <= list.bottom,
            listScrolled: document.querySelector('[role=listbox]')!.scrollTop > 0,
          };
        });
        // The page itself never scrolls; only the list of rooms does.
        if (width === 1280) expect(layout.overflow).toBeLessThanOrEqual(0);
        expect(layout.selectedInList).toBe(true);
        expect(layout.listScrolled).toBe(true);
      }
      await shot(`property-workbench-${state}-${width}`);
    });
  }
}

// The grid puts both panels in one column below 880px of its own width.
test('property workbench room at 1000', async ({ page, api, shot }) => {
  await page.setViewportSize({ width: 1000, height: 720 });
  api({ ...loggedIn, 'GET /api/v1/me': { json: me }, 'GET /api/v1/properties': { json: list } });
  await page.goto(at(mixed.id, room(2, 3)));
  await expect(page.locator('.ant-descriptions')).toBeVisible();
  await shot('property-workbench-room-1000');
});
