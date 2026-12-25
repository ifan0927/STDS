import type {
  PropertyList,
  PropertyListItem,
  RoomList,
  RoomListItem,
  RoomType,
} from '../../src/app/api/generated/client/model';
import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';
import { properties } from './property-list-data';

// The second and the last property ended management.
const [fifty, none, mixed, ended] = [0, 1, 2, 4].map((i) => properties[i]);
const list: PropertyList = { items: [fifty, none, mixed, ended], page: 1, pageSize: 100, total: 4 };
const me = {
  ...adminMe,
  allowedActions: [...adminMe.allowedActions, 'leasing.property.list', 'leasing.room.list'],
};

type Sample = [number: string, type: RoomType, floor: string, area?: number, inactive?: boolean];
const reply = (items: RoomListItem[]): ApiReply => ({
  json: { items, page: 1, pageSize: 100, total: items.length } satisfies RoomList,
});
function rooms(property: PropertyListItem, samples: Sample[]): ApiReply {
  return reply(roomItems(property, samples));
}
function roomItems(property: PropertyListItem, samples: Sample[]): RoomListItem[] {
  const place = properties.indexOf(property);
  return samples.map(([number, type, floor, area, inactive], index): RoomListItem => ({
    id: room(place, index),
    propertyId: property.id,
    propertyDisplayName: property.displayName,
    ...{ number, type, floor, ...(area === undefined ? {} : { areaHundredths: area }) },
    ...{ status: inactive ? 'inactive' : 'rentable', allowedActions: [], blockedActions: [] },
  }));
}
const room = (place: number, index: number) =>
  `0193f0b0-0000-7000-8000-${String(place).padStart(4, '0')}${String(index).padStart(8, '0')}`;
const at = (property: PropertyListItem | string, index?: number) =>
  `/workbench?property=${typeof property === 'string' ? property : property.id}` +
  (index === undefined
    ? ''
    : `&room=${room(properties.indexOf(property as PropertyListItem), index)}`);

// Fifty rooms on five floors, in room number order.
const fiftySamples = Array.from({ length: 50 }, (_, i): Sample => {
  const floor = Math.floor(i / 10) + 1;
  const type = i >= 48 ? 'apartment' : i % 7 === 3 ? 'shared' : 'suite';
  const number = `${floor}${String((i % 10) + 1).padStart(2, '0')}`;
  return [number, type, `${floor} 樓`, 612 + ((i * 137) % 900), i === 13 || i === 26];
});
const fiftyRooms = rooms(fifty, fiftySamples);
// Every type, a 20-character number, a parking space with neither floor nor
// area, a disabled room, in the backend's order (LEASE-023).
const mixedSamples: Sample[] = [
  ['2F-2', 'suite', '2 樓', 825],
  ['2F-10', 'shared', '2 樓', 450, true],
  ['99', 'apartment', '9 樓', 2860],
  ['101', 'house', '1 樓', 4512],
  ['A2', 'suite', '3 樓', 700],
  ['A10', 'suite', '3 樓', 1050],
  ['B1景觀露台套房含獨立儲藏室及洗衣工作間', 'suite', '頂樓加蓋', 1838],
  ['車位2', 'parking', ''],
  ['車位10', 'parking', 'B1', 375],
];
// Every property, in the backend's order; the second property has no rooms.
const everyRoom = [fifty, mixed, ended].flatMap((property) =>
  roomItems(property, property === fifty ? fiftySamples : mixedSamples),
);
const ok = { json: list };
const failed = (what: string) => problem(500, `無法載入${what}清單，請稍後再試。`, 'internal');

const cases: readonly [string, string, ApiReply, ApiReply, string][] = [
  ['all-properties', '/workbench', ok, reply(everyRoom), '.heading:has-text("天晴大廈")'],
  ['property', at(mixed), ok, rooms(mixed, mixedSamples), '[role=option]:has-text("2F-10")'],
  ['room', at(mixed, 3), ok, rooms(mixed, mixedSamples), '.ant-descriptions'],
  ['fifty', at(fifty, 44), ok, fiftyRooms, '.ant-descriptions'],
  ['no-rooms', at(none), ok, rooms(none, []), 'text=尚無房間'],
  ['parking', at(ended, 7), ok, rooms(ended, mixedSamples), '.ant-descriptions'],
  ['loading', at(mixed, 3), 'pending', 'pending', '.ant-spin-spinning'],
  ['loading-rooms', at(mixed, 3), ok, 'pending', 'text=正在讀取房間'],
  ['error', at(mixed), failed('物業'), 'pending', '.ant-alert-error'],
  ['rooms-error', at(mixed), ok, failed('房間'), '.ant-alert-error'],
  ['room-not-found', at(mixed, 99), ok, rooms(mixed, mixedSamples), 'text=找不到此房間'],
  ['property-not-found', at('not-an-id'), ok, rooms(mixed, []), 'text=找不到此物業'],
  ['forbidden', at(mixed), ok, ok, '.ant-result-403'],
];

for (const width of [1280, 1440, 1920]) {
  for (const [state, url, propertyReply, roomReply, waitFor] of cases) {
    test(`property workbench ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api(
        state === 'forbidden'
          ? loggedIn
          : {
              ...loggedIn,
              'GET /api/v1/me': { json: me },
              'GET /api/v1/properties': propertyReply,
              'GET /api/v1/rooms': roomReply,
            },
      );
      await page.goto(url);
      await expect(page.locator(waitFor).first()).toBeVisible();
      if (!state.startsWith('loading')) {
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
            overflowX: root.scrollWidth - root.clientWidth,
            selectedText: document.querySelector('[aria-selected=true]')!.textContent.trim(),
            selectedInList: selected.top >= list.top && selected.bottom <= list.bottom,
            listScrolled: document.querySelector('[role=listbox]')!.scrollTop > 0,
          };
        });
        // The page itself never scrolls; only the list of rooms does.
        if (width === 1280) expect(layout.overflow).toBeLessThanOrEqual(0);
        expect(layout.overflowX).toBeLessThanOrEqual(0);
        expect(layout.selectedText).toBe('505');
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
  api({
    ...loggedIn,
    'GET /api/v1/me': { json: me },
    'GET /api/v1/properties': ok,
    'GET /api/v1/rooms': rooms(mixed, mixedSamples),
  });
  await page.goto(at(mixed, 3));
  await expect(page.locator('.ant-descriptions')).toBeVisible();
  await shot('property-workbench-room-1000');
});

// Searching every property: the room chosen first stays on the right.
const searches: readonly [string, string, RoomListItem[], string][] = [
  ['search', '2f', everyRoom.filter(({ number }) => number.startsWith('2F')), '[role=listbox]'],
  ['search-no-match', 'B12', [], 'text=沒有符合條件的房間'],
];
for (const width of [1280, 1440, 1920]) {
  for (const [state, text, found, waitFor] of searches) {
    test(`property workbench ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      const replies = { ...loggedIn, 'GET /api/v1/me': { json: me }, 'GET /api/v1/properties': ok };
      api({ ...replies, 'GET /api/v1/rooms': reply(everyRoom) });
      await page.goto(`/workbench?room=${room(properties.indexOf(mixed), 0)}`);
      await expect(page.locator('.ant-descriptions')).toBeVisible();
      api({ ...replies, 'GET /api/v1/rooms': reply(found) });
      await page.getByPlaceholder('房號').fill(text);
      await expect(page.locator('[role=option]')).toHaveCount(found.length);
      await expect(page.locator(waitFor).first()).toBeVisible();
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`property-workbench-${state}-${width}`);
    });
  }
}
