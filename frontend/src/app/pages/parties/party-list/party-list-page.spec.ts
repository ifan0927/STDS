import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import {
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  PlusOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';

import type { Party, PartyList } from '../../../api/generated/client/model';
import { routes } from '../../../app.routes';

const list = 'leasing.party.list';
const create = 'leasing.party.create';

const defaults = { page: '1', pageSize: '20', sort: 'name' };
const longName =
  '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司';
function party(
  id: number,
  name: string,
  phones: string[],
  category: Party['category'] = 'person',
): Party {
  return {
    id: String(id),
    name,
    category,
    phones,
    allowedActions: ['leasing.party.update'],
    blockedActions: [],
  };
}
const companies = [
  party(
    1,
    longName,
    ['02-2765-1101', '02-2765-1102', '02-2765-1103', '02-2765-1104', '02-2765-1105'],
    'company',
  ),
  party(2, '大明有限公司', ['04-2233-4567'], 'company'),
];
const namesakes = [
  party(3, '王小明', ['0912-345-678', '02-2345-6789']),
  { ...party(4, '王小明', ['0933-111-222']), allowedActions: [] },
];
const people = [
  ...namesakes,
  party(5, '李小華', []),
  ...Array.from({ length: 21 }, (_, i) => party(i + 6, '陳小明' + String(i).padStart(2, '0'), [])),
];
const all = [...companies, ...people];
const firstPage = all.slice(0, 20);

describe('PartyListPage', () => {
  let harness: RouterTestingHarness;
  let root: HTMLElement;
  let http: HttpTestingController;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes, withComponentInputBinding()),
        provideHttpClient(),
        provideHttpClientTesting(),
        provideNzIcons([
          HomeOutline,
          LogoutOutline,
          MenuFoldOutline,
          PlusOutline,
          TeamOutline,
          UserOutline,
        ]),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  async function answer(
    items: Party[],
    expected: Record<string, string> = {},
    total = items.length,
  ) {
    const request = await vi.waitFor(() =>
      http.expectOne((r) => r.method === 'GET' && r.url === '/api/v1/parties'),
    );
    const params = request.request.params;
    expect(Object.fromEntries(params.keys().map((key) => [key, params.get(key)]))).toEqual({
      ...defaults,
      ...expected,
    });
    request.flush({
      items,
      page: Number(expected['page'] ?? 1),
      pageSize: 20,
      total,
    } satisfies PartyList);
    await harness.fixture.whenStable();
  }

  async function open(allowedActions = [list], url = '/parties') {
    const navigation = harness.navigateByUrl(url);
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions });
    await navigation;
    if (allowedActions.includes(list)) await answer(firstPage, {}, all.length);
    else await harness.fixture.whenStable();
    root = harness.routeNativeElement!;
  }

  function rows() {
    return Array.from(root.querySelectorAll('tbody tr'), (row) =>
      Array.from(row.querySelectorAll('td'), (cell) =>
        cell.textContent.trim().replace(/\s+/g, ' '),
      ),
    );
  }

  async function click(selector: string, text = '') {
    const target = Array.from(root.querySelectorAll<HTMLElement>(selector)).find((element) =>
      element.textContent.includes(text),
    );
    target!.click();
  }

  async function search(q: string) {
    root.querySelector<HTMLInputElement>('input[type=search]')!.value = q;
    await click('button', '搜尋');
  }

  it('hides the menu link and shows the forbidden screen even with create access', async () => {
    await open([create, 'platform.user.list', 'leasing.facility.list']);
    expect(root.querySelector('nav a[href="/parties"]')).toBeNull();
    expect(root.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.textContent).not.toContain('新增客戶');
    expect(root.querySelector('app-list')).toBeNull();
  });

  it.each([true, false])('shows a standalone link and gates create (%s)', async (allowed) => {
    await open(allowed ? [list, create] : [list]);
    const link = root.querySelector('nav a[href="/parties"]');
    expect(link?.textContent.trim()).toBe('客戶');
    expect(link?.closest('[nz-submenu]')).toBeNull();
    expect(root.querySelector('[pageActions]')?.textContent.trim()).toBe(
      allowed ? '新增客戶' : undefined,
    );
  });

  it('keeps the full 50-character name in the cell title', async () => {
    await open();
    const cells = Array.from(root.querySelectorAll<HTMLTableCellElement>('tbody td:first-child'));
    const cell = cells.find((item) => item.textContent.trim().length === 50);
    expect(cell).toBeDefined();
    expect(cell!.title).toBe(cell!.textContent.trim());
  });

  it('shows the first phone, count, missing value and only row-granted edits', async () => {
    await open();
    expect(rows()).toContainEqual(['李小華', '個人', '—', '編輯']);
    expect(rows()).toContainEqual(['王小明', '個人', '0912-345-678 等 2 筆', '編輯']);
    expect(rows()).toContainEqual(['王小明', '個人', '0933-111-222', '']);
    expect(rows().find(([name]) => name.length === 50)).toEqual([
      expect.stringContaining('三和'),
      '公司',
      '02-2765-1101 等 5 筆',
      '編輯',
    ]);
  });

  it('opens the party list from home with only list permission', async () => {
    await open([list], '/');
    expect(TestBed.inject(Router).url).toBe('/parties');
  });

  it('sends names and phone queries unchanged and displays server matches', async () => {
    await open();
    await search('王小明');
    await answer(namesakes, { q: '王小明' });
    expect(rows().map(([name]) => name)).toEqual(['王小明', '王小明']);
    for (const q of ['0912-345-678', '0912345678', '0223456789']) {
      await search(q);
      await answer([namesakes[0]], { q });
      expect(rows()).toEqual([['王小明', '個人', '0912-345-678 等 2 筆', '編輯']]);
    }
  });

  it('combines category and search and clears both after an empty result', async () => {
    await open();
    const initial = rows();
    await click('label', '個人');
    await answer(people.slice(0, 20), { category: 'person' }, people.length);
    expect(rows().map((row) => row[1])).toEqual(Array(20).fill('個人'));
    await click('label', '公司');
    await answer(companies, { category: 'company' });
    expect(rows().map((row) => row[1])).toEqual(['公司', '公司']);
    await search('王小明');
    await answer([], { q: '王小明', category: 'company' });
    expect(root.textContent).toContain('沒有符合條件的客戶');
    await click('button', '清除');
    await answer(firstPage, {}, all.length);
    expect(root.querySelector<HTMLInputElement>('input[type=search]')!.value).toBe('');
    expect(TestBed.inject(Router).url).toBe('/parties');
    expect(rows()).toEqual(initial);
  });

  it('pages through all names in order and returns to the first twenty', async () => {
    await open();
    const first = rows();
    expect(first).toHaveLength(20);
    await click('.ant-pagination-next button');
    await answer(all.slice(20), { page: '2' }, all.length);
    expect(rows()).toHaveLength(6);
    const names = [...first, ...rows()].map(([name]) => name);
    expect(names).toEqual(all.map((item) => item.name));
    await click('.ant-pagination-prev button');
    await answer(firstPage, {}, all.length);
    expect(rows()).toEqual(first);
    await click('th', '名稱');
    const descending = [...all].reverse().slice(0, 20);
    await answer(descending, { sort: '-name' }, all.length);
    expect(rows().map(([name]) => name)).toEqual(descending.map((item) => item.name));
  });
});
