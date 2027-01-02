import type {
  PropertyList,
  PropertyListItem,
  RentCycle,
  Room,
  RoomList,
  RoomListItem,
  RoomType,
} from '../../src/app/api/generated/client/model';
import {
  activeLeasePath,
  tabReplies,
  workbenchPage,
  workbenchReplies,
  adminMe,
  loggedIn,
  problem,
} from './fixtures';
import { expect, test, type ApiMap, type ApiReply } from './harness';
import { properties } from './property-list-data';

// The second and the last property ended management.
const [fifty, none, mixed, ended] = [0, 1, 2, 4].map((i) => properties[i]);
const list: PropertyList = { items: [fifty, none, mixed, ended], page: 1, pageSize: 100, total: 4 };
const me = {
  ...adminMe,
  allowedActions: [
    ...adminMe.allowedActions,
    'leasing.property.list',
    'leasing.room.list',
    'leasing.room.view',
  ],
};

type Sample = [number: string, type: RoomType, floor: string, area?: number, inactive?: boolean];
const reply = (items: RoomListItem[]): ApiReply => ({
  json: { items, page: 1, pageSize: 100, total: items.length } satisfies RoomList,
});
function rowsReply(reply: ApiReply): ApiReply {
  if (reply === 'pending' || reply.status) return reply;
  return { json: workbenchPage((reply.json as RoomList).items) };
}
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
    ...{
      status: inactive ? 'inactive' : 'rentable',
      allowedActions: number === 'A2' ? [] : ['leasing.room.update'],
      blockedActions: [],
    },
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

// What GET /rooms/{id} adds to a list item, by room number; others have nothing.
type Extra = Pick<Room, 'rents' | 'facilities' | 'note'>;
const rent = (cycle: RentCycle, monthlyRent: number, halves: number, amountDue: number) => ({
  ...{ cycle, monthlyRent, billingHalfMonths: halves, amountDue },
});
const facility = (n: number, name: string, status: 'active' | 'inactive' = 'active') => ({
  ...{ id: `0193f0c0-0000-7000-8000-${String(n).padStart(12, '0')}`, name, status },
});
const fourWays = [
  rent('annual', 8000, 23, 92000),
  rent('semiannual', 8200, 12, 49200),
  rent('quarterly', 8300, 6, 24900),
  rent('monthly', 8500, 2, 8500),
];
const suite = ['冷氣', '冰箱', '洗衣機', '書桌'].map((name, i) => facility(i + 1, name));
const clauses = [
  '入住前請和房東一起抄水電表度數並拍照，退租時以此為準。',
  '垃圾依清潔隊時間分類，資源回收放在一樓後門的藍色桶子。',
  '晚上十點後請降低音量，走廊與樓梯不得堆放私人物品。',
];
const longNote = Array.from(
  Array.from({ length: 80 }, (_, i) => `第 ${i + 1} 條：${clauses[i % 3]}`).join('\n'),
)
  .slice(0, 2000)
  .join('');
const extras: Record<string, Extra> = {
  '2F-2': {
    rents: fourWays,
    facilities: [...suite, facility(6, '第四台', 'inactive')],
    note: '靠電梯，窗戶朝東。\n陽台不得加裝鐵窗。',
  },
  // Five-digit monthly rents, the widest amounts a cell shows.
  '101': {
    rents: [
      rent('annual', 38500, 23, 442750),
      rent('semiannual', 39200, 12, 235200),
      rent('quarterly', 39500, 6, 118500),
      rent('monthly', 39800, 2, 39800),
    ],
    facilities: suite.slice(0, 2),
    note: '',
  },
  A2: { rents: [rent('monthly', 12800, 2, 12800)], facilities: suite.slice(0, 1), note: '' },
  '505': { rents: fourWays.slice(1), facilities: suite, note: '靠電梯，窗戶朝東。' },
  B1景觀露台套房含獨立儲藏室及洗衣工作間: { rents: fourWays, facilities: suite, note: longNote },
  車位2: {
    rents: [rent('semiannual', 6850, 11, 37675), rent('monthly', 3000, 2, 3000)],
    facilities: [],
    note: '',
  },
};
// GET /rooms/{id} for every room a list reply names, or `room` for each of them.
function details(rooms: ApiReply, room?: ApiReply): ApiMap {
  const items = rooms === 'pending' ? [] : ((rooms.json as Partial<RoomList>).items ?? []);
  const none: Extra = { rents: [], facilities: [], note: '' };
  return Object.fromEntries(
    items.map((item) => [
      `GET /api/v1/rooms/${item.id}`,
      room ?? {
        json: {
          ...item,
          hasMeter: true,
          voidedLeases: [],
          ...(extras[item.number] ?? none),
        } satisfies Room,
      },
    ]),
  );
}
const ok = { json: list };
const failed = (what: string) => problem(500, `無法載入${what}清單，請稍後再試。`, 'internal');
const mixedRooms = rooms(mixed, mixedSamples);
const internal = problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal');
const gone = problem(404, '找不到此房間', 'leasing.room_not_found');

const cases: readonly [string, string, ApiReply, ApiReply, string, ApiReply?][] = [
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
  ['rents', at(mixed, 0), ok, mixedRooms, 'strong:has-text("$92,000")'],
  ['one-rent', at(mixed, 4), ok, mixedRooms, 'strong:has-text("$12,800")'],
  ['five-digits', at(mixed, 3), ok, mixedRooms, 'strong:has-text("$442,750")'],
  ['no-rents', at(mixed, 1), ok, mixedRooms, 'text=尚無繳法'],
  ['long-note', at(mixed, 6), ok, mixedRooms, '.ant-descriptions'],
  // The spinner of the room panel, not of the list on the left.
  [
    'loading-room',
    at(mixed, 0),
    ok,
    mixedRooms,
    'app-grid-item:last-child .ant-spin-spinning',
    'pending',
  ],
  ['room-error', at(mixed, 0), ok, mixedRooms, '.ant-alert-error', internal],
  ['room-gone', at(mixed, 0), ok, mixedRooms, 'text=找不到此房間', gone],
];

for (const width of [1280, 1440, 1920]) {
  for (const [state, url, propertyReply, roomReply, waitFor, room] of cases) {
    test(`property workbench ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api(
        state === 'forbidden'
          ? loggedIn
          : {
              ...loggedIn,
              'GET /api/v1/me': { json: me },
              'GET /api/v1/properties': propertyReply,
              'GET /api/v1/workbench-rows': rowsReply(roomReply),
              ...details(roomReply, room),
            },
      );
      await page.goto(url);
      await expect(page.locator(waitFor).first()).toBeVisible();
      if (!state.startsWith('loading')) {
        await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      }
      if (state === 'loading-room') {
        // Only the room loads: the list on the left is already there.
        await expect(page.locator('app-grid-item:first-child .ant-spin-spinning')).toHaveCount(0);
        await expect(page.locator('app-selectable-list [role=option]')).toHaveCount(9);
      }
      if (state === 'fifty') {
        await expect(page.locator('app-selectable-list [role=option]')).toHaveCount(50);
        const layout = await page.evaluate(() => {
          const root = document.scrollingElement!;
          const box = (selector: string) =>
            document.querySelector(selector)!.getBoundingClientRect();
          const list = box('[role=listbox]');
          const selected = box('[role=option][aria-selected=true]');
          return {
            overflow: root.scrollHeight - root.clientHeight,
            overflowX: root.scrollWidth - root.clientWidth,
            selectedText: document
              .querySelector('[role=option][aria-selected=true]')!
              .textContent.trim(),
            selectedInList: selected.top >= list.top && selected.bottom <= list.bottom,
            listScrolled: document.querySelector('[role=listbox]')!.scrollTop > 0,
          };
        });
        // The page itself never scrolls; only the list of rooms does.
        if (width === 1280) expect(layout.overflow).toBeLessThanOrEqual(0);
        expect(layout.overflowX).toBeLessThanOrEqual(0);
        expect(layout.selectedText).toBe('505 空房');
        expect(layout.selectedInList).toBe(true);
        expect(layout.listScrolled).toBe(true);
      }
      if (state === 'five-digits') {
        // Neither line of a way to pay wraps: each is a single line box.
        const lines = await page.evaluate(() =>
          Array.from(
            document.querySelectorAll(
              'nz-descriptions:nth-of-type(2) .ant-descriptions-item-content :is(strong, span)',
            ),
            (line) => line.getClientRects().length,
          ),
        );
        expect(lines).toEqual(Array(8).fill(1));
      }
      await shot(`property-workbench-${state}-${width}`);
      if (state === 'long-note') {
        await shot(`property-workbench-${state}-full-${width}`, { fullPage: true });
      }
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
    'GET /api/v1/workbench-rows': rowsReply(mixedRooms),
    ...details(mixedRooms),
  });
  await page.goto(at(mixed, 3));
  await expect(page.locator('.ant-descriptions').first()).toBeVisible();
  await shot('property-workbench-room-1000');
});

// Searching every property: keep the chosen room only if it matches.
const searches: readonly [string, string, RoomListItem[], string][] = [
  ['search', '2f', everyRoom.filter(({ number }) => number.startsWith('2F')), '[role=listbox]'],
  ['search-no-match', 'B12', [], 'text=沒有符合條件的房間或房客'],
];
for (const width of [1280, 1440, 1920]) {
  for (const [state, text, found, waitFor] of searches) {
    test(`property workbench ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      const replies = { ...loggedIn, 'GET /api/v1/me': { json: me }, 'GET /api/v1/properties': ok };
      api({
        ...replies,
        'GET /api/v1/workbench-rows': rowsReply(reply(everyRoom)),
        ...details(reply(everyRoom)),
      });
      await page.goto(`/workbench?room=${room(properties.indexOf(mixed), 0)}`);
      await expect(page.locator('.ant-descriptions').first()).toBeVisible();
      api({
        ...replies,
        'GET /api/v1/workbench-rows': rowsReply(reply(found)),
        ...details(reply(everyRoom)),
      });
      await page.getByPlaceholder('房號、房客或電話').fill(text);
      await expect(page.locator('[role=option]')).toHaveCount(found.length);
      await expect(page.locator(waitFor).first()).toBeVisible();
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`property-workbench-${state}-${width}`);
    });
  }
}

test.describe('LEASE-038 walkthrough', () => {
  for (const width of [1280, 1920]) {
    test(`filters, history and long labels at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      const replies = { ...loggedIn, ...workbenchReplies, 'GET /api/v1/me': { json: me } };
      api(replies);
      await page.goto('/workbench?view=unknown');
      const list = page.locator('app-selectable-list');
      const options = list.getByRole('option');
      const toggle = (label: string) =>
        list.locator('nz-segmented').getByText(label, { exact: true }).click();
      async function capture(view: string, count: string) {
        await expect(list.getByText(count, { exact: true })).toBeVisible();
        await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
        await shot(`property-workbench-${view}-${width}`);
      }
      await expect(options).toHaveCount(180);
      await expect(list.locator('.heading')).toHaveCount(7);
      await capture('all', '全部 180 筆');
      await toggle('快到期');
      await expect(page).toHaveURL(/view=expiring/);
      await page.reload();
      await expect(list.locator('.heading')).toHaveText([
        '已到期或 60 天內到期',
        '到期超過 90 天，尚未處理',
      ]);
      await expect(options.last()).toContainText('已到期 120 天');
      await expect(options.nth(2)).toContainText('和安大樓 已簽新約');
      const firstLines = await options.evaluateAll((rows) =>
        rows.slice(0, 2).map((row) =>
          row
            .querySelector('span')!
            .title.split(' ')
            .map((part) => part.length),
        ),
      );
      expect(firstLines).toEqual([
        [20, 3],
        [3, 50],
      ]);
      const layout = await list.evaluate((element) => {
        const box = (selector: string) => element.querySelector(selector)!.getBoundingClientRect();
        const panels = Array.from(document.querySelectorAll('app-grid-item'), (node) =>
          node.getBoundingClientRect(),
        );
        const [left, right] = panels;
        return {
          gap: right.left - left.right,
          left: left.width,
          right: right.width,
          filterGap: box('nz-segmented').top - box('nz-select').bottom,
          row: box('[role=option]').height,
          overflow: document.documentElement.scrollWidth - window.innerWidth,
        };
      });
      expect(layout).toEqual({
        gap: 24,
        left: width === 1280 ? 328 : 464,
        right: width === 1280 ? 680 : 952,
        filterGap: 8,
        row: 54,
        overflow: 0,
      });
      await capture('expiring', '快到期 8 筆');
      await options.filter({ hasText: 'A05 陳小華' }).click();
      await expect(page.locator('.ant-card-head-title')).toHaveText('和安大樓 A05 陳小華');
      await expect(page.locator('.ant-descriptions').first()).toBeVisible();
      await toggle('空房');
      await expect(options).toHaveCount(169);
      await expect(list.locator('.heading')).toHaveCount(7);
      await capture('vacant', '空房 169 筆');
      await page.goBack();
      await expect(list.getByText('快到期 8 筆')).toBeVisible();
      await expect(list.locator('[role=option][aria-selected=true]')).toContainText('剩餘 12 天');
      await list.locator('nz-select').click();
      await page.locator('nz-option-item').getByText('和安大樓').click();
      await expect(list.getByText('快到期 6 筆')).toBeVisible();
      await expect(options.locator('.secondary')).toHaveText(['已簽新約']);
      await expect(options.first()).toHaveCSS('height', '36px');
      await expect(options.nth(2)).toHaveCSS('height', '54px');
      await capture('expiring-property', '快到期 6 筆');
      api({ ...replies, 'GET /api/v1/workbench-rows': { json: workbenchPage([]) } });
      await page.goto('/workbench?view=expiring');
      await expect(list.getByText('沒有符合條件的房間或房客')).toBeVisible();
      await capture('expiring-empty', '快到期 0 筆');
      await toggle('空房');
      await expect(list.getByText('沒有空房')).toBeVisible();
      await capture('vacant-empty', '空房 0 筆');
    });
  }
});

for (const width of [1280, 1920]) {
  for (const [name, number, tab, expected] of [
    ['active', 'A05', '租約', '$11,600（已收 $11,600）'],
    ['expired', 'B01', '租約', '租約已於 2026-08-30 到期'],
    ['unpaid', 'A01', '租約', '$11,600（未收）'],
    ['vacant-room', 'A10', '房間資料', '啟用中'],
    ['occupied-room', 'A05', '房間資料', '冷氣、冰箱'],
    ['long-lease', 'A02', '租約', '240 期'],
    ['inactive', 'A09', '房間資料', '恢復'],
    ['upcoming', 'A08', '租約', '未開始'],
    ['empty-lease', 'A10', '租約', '此房間目前沒有租約'],
  ]) {
    test(`workbench tabs ${name} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api({ ...loggedIn, ...tabReplies, 'GET /api/v1/me': { json: me } });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: number }).click();
      const target = page.getByRole('tab', { name: tab });
      if (name === 'occupied-room' || name === 'empty-lease') await target.click();
      await expect(target).toHaveAttribute('aria-selected', 'true');
      const panel = page.locator('app-grid-item').last();
      await expect(panel.getByText(expected, { exact: false }).first()).toBeVisible();
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      if (name === 'active' || name === 'occupied-room') {
        const blocks = panel.locator(
          name === 'active' ? 'app-lease-data > div' : 'div:has(> app-room-data)',
        );
        await expect(blocks).toHaveCSS('row-gap', '16px');
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      }
      await shot(`property-workbench-${name}-${width}`);
      if (name === 'occupied-room') {
        await page.reload();
        await expect(target).toHaveAttribute('aria-selected', 'true');
        await expect(panel.getByText('冷氣、冰箱')).toBeVisible();
      }
    });
  }
}

for (const [state, message, response] of [
  ['loading', '載入中', 'pending'],
  ['error', '無法讀取租約', problem(500, '無法讀取租約', 'internal')],
  ['notFound', '找不到此租約', problem(404, '找不到此租約', 'leasing.lease_not_found')],
  ['forbidden', '您沒有檢視此頁的權限', problem(403, '沒有權限', 'forbidden')],
] as const) {
  test(`workbench lease ${state}`, async ({ page, api, shot }) => {
    api({
      ...loggedIn,
      ...tabReplies,
      'GET /api/v1/me': { json: me },
      [activeLeasePath]: response,
    });
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    await expect(page.locator('app-lease-data').getByText(message)).toBeVisible();
    await shot(`property-workbench-lease-${state}`);
    await page.getByRole('tab', { name: '房間資料' }).click();
    await expect(page.getByText('冷氣、冰箱')).toBeVisible();
  });
}

test('mixed workbench rows centre two contiguous lines', async ({ page, api, shot }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  const longName = '三和河岸生活園區第一期青年共居住宅東側別館';
  api({
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/me': { json: me },
    'GET /api/v1/workbench-rows': (query) => {
      const response = tabReplies['GET /api/v1/workbench-rows'](query);
      for (const row of response.json.items) {
        const { room, lease } = row;
        if (lease)
          row.lease = { ...lease, hasNext: ['A02', 'A01', 'A04', 'A06'].includes(room.number) };
        if (room.number === 'C01') room.propertyDisplayName = longName;
      }
      return response;
    },
  });
  await page.goto('/workbench?view=expiring');
  const list = page.locator('app-selectable-list');
  const rows = list.getByRole('option');
  await expect(list.getByText(longName, { exact: true })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  expect(
    await list
      .getByText(longName, { exact: true })
      .evaluate((el) => el.scrollWidth > el.clientWidth),
  ).toBe(true);
  await expect(list.getByText(longName, { exact: true })).toBeInViewport();
  const clipped = await rows.filter({ hasText: 'C01' }).evaluate((row) => {
    const box = row.getBoundingClientRect();
    const first = row.querySelector('span')!.getBoundingClientRect();
    const second = row.querySelector('.secondary')!.getBoundingClientRect();
    return {
      height: box.height,
      secondHeight: second.height,
      fullWidth: second.left === first.left && second.right === box.right - 8,
    };
  });
  expect(clipped).toEqual({ height: 54, secondHeight: 22, fullWidth: true });
  await shot('property-workbench-clipped');
  await list.locator('nz-select').click();
  await page.locator('nz-option-item').getByText('和安大樓').click();
  await expect(rows).toHaveCount(6);
  await rows.nth(2).click();
  await expect(page.locator('app-lease-data .ant-descriptions').first()).toBeVisible();
  await expect(rows.nth(2)).toHaveAttribute('aria-selected', 'true');
  await expect(rows.nth(2)).toHaveAccessibleName('A01 王小明 已簽新約 已到期 3 天');
  await page.evaluate(() => document.fonts.ready);

  const layout = await rows.evaluateAll((options) =>
    options.map((row) => {
      const box = row.getBoundingClientRect();
      const first = row.querySelector('span')!.getBoundingClientRect();
      const secondary = row.querySelector<HTMLElement>('.secondary');
      const second = secondary?.getBoundingClientRect();
      const tag = row.querySelector('nz-tag')?.getBoundingClientRect();
      return {
        height: box.height,
        firstHeight: first.height,
        secondHeight: second?.height,
        top: first.top - box.top,
        bottom: box.bottom - (second ?? first).bottom,
        gap: second && second.top - first.bottom,
        tagOnFirstLine: tag && tag.top >= first.top && tag.bottom <= first.bottom,
        fullWidth: second && second.left === first.left && second.right === box.right - 8,
      };
    }),
  );
  expect(layout.map((row) => row.height)).toEqual([36, 54, 54, 54, 36, 54]);
  for (const index of [1, 2, 3, 5]) {
    const row = layout[index];
    expect(row.firstHeight).toBe(22);
    expect(row.secondHeight).toBe(22);
    expect(row.top).toBe(5);
    expect(row.bottom).toBe(5);
    expect(row.gap).toBe(0);
    expect(row.gap).toBeLessThan(row.top + layout[index - 1].bottom);
    expect(row.fullWidth).toBe(true);
  }
  expect(layout[2].tagOnFirstLine).toBe(true);
  await shot('property-workbench-mixed');

  await list.locator('nz-segmented').getByText('全部', { exact: true }).click();
  const single = rows.filter({ hasText: 'A07' });
  await expect(single).toBeVisible();
  await expect(single.locator('.secondary, nz-tag')).toHaveCount(0);
  expect(await single.evaluate((row) => row.getBoundingClientRect().height)).toBe(36);
});
