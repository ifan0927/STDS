import type { Party, PartyList } from '../../src/app/api/generated/client/model';
import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

function party(
  n: number,
  name: string,
  phones: string[],
  category: Party['category'] = 'person',
): Party {
  return {
    id: `0193f0a0-0000-7000-8000-${String(n).padStart(12, '0')}`,
    name,
    category,
    phones,
    allowedActions: [],
    blockedActions: [],
  };
}

const items = [
  party(
    1,
    '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司',
    ['02-2765-1101', '02-2765-1102', '02-2765-1103', '02-2765-1104', '02-2765-1105'],
    'company',
  ),
  party(2, '大明有限公司', ['04-2233-4567'], 'company'),
  party(3, '王小明', ['0912-345-678', '02-2345-6789']),
  party(4, '王小明', ['0933-111-222']),
  party(5, '江明哲', ['0928-630-401']),
  party(6, '何佳玲', ['0928-630-402']),
  party(7, '吳玉芳', ['0928-630-403']),
  party(8, '李大同', ['0928-630-404']),
  party(9, '李小華', []),
  party(10, '周淑芬', ['0928-630-405']),
];
const ready: PartyList = { items, page: 1, pageSize: 20, total: items.length };
const empty: PartyList = { ...ready, items: [], total: 0 };
const me = { ...adminMe, allowedActions: [...adminMe.allowedActions, 'leasing.party.list'] };

const cases: readonly { state: string; reply: ApiReply; waitFor: string }[] = [
  { state: 'ready', reply: { json: ready }, waitFor: 'td:has-text("等 5 筆")' },
  { state: 'empty', reply: { json: empty }, waitFor: 'text=尚無客戶' },
  { state: 'no-match', reply: { json: ready }, waitFor: 'text=沒有符合條件的客戶' },
  { state: 'loading', reply: 'pending', waitFor: '.ant-spin-spinning' },
  {
    state: 'error',
    reply: problem(500, '無法載入客戶清單，請稍後再試。', 'internal'),
    waitFor: '.ant-alert-error',
  },
];

for (const { state, reply, waitFor } of cases) {
  test(`party list ${state}`, async ({ page, api, shot }) => {
    const session = { ...loggedIn, 'GET /api/v1/me': { json: me } };
    api({ ...session, 'GET /api/v1/parties': reply });
    await page.goto('/parties');
    if (state === 'no-match') {
      await expect(page.locator('tbody td').first()).toBeVisible();
      api({ ...session, 'GET /api/v1/parties': { json: empty } });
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

test('party list forbidden', async ({ page, api, shot }) => {
  api(loggedIn);
  await page.goto('/parties');
  await expect(page.locator('.ant-result-403')).toBeVisible();
  await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
  await shot('party-list-forbidden');
});
