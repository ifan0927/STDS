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

import { properties } from '../../../../../e2e/ui-shots/property-list-data';
import type { PropertyList, PropertyListItem } from '../../../api/generated/client/model';
import { routes } from '../../../app.routes';

const list = 'leasing.property.list';
const firstPage = properties.slice(0, 20);
const managed = properties.filter((item) => item.status === 'managed');
const ended = properties.filter((item) => item.status === 'ended');

describe('PropertyListPage', () => {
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
    items: PropertyListItem[],
    expected: Record<string, string> = {},
    total = properties.length,
  ) {
    const request = await vi.waitFor(() =>
      http.expectOne((r) => r.method === 'GET' && r.url === '/api/v1/properties'),
    );
    const params = request.request.params;
    expect(Object.fromEntries(params.keys().map((key) => [key, params.get(key)]))).toEqual({
      page: '1',
      pageSize: '20',
      sort: 'name',
      ...expected,
    });
    request.flush({
      items,
      page: Number(expected['page'] ?? 1),
      pageSize: 20,
      total,
    } satisfies PropertyList);
    await harness.fixture.whenStable();
  }

  async function open(
    allowedActions = [list],
    url = '/properties',
    items = firstPage,
    expected: Record<string, string> = {},
    total = properties.length,
  ) {
    const navigation = harness.navigateByUrl(url);
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions });
    await navigation;
    if (allowedActions.includes(list)) await answer(items, expected, total);
    await harness.fixture.whenStable();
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

  it('opens the property list from home with only list permission', async () => {
    await open([list], '/');
    expect(TestBed.inject(Router).url).toBe('/properties');
  });

  it('keeps the forbidden URL and hides the menu and actions', async () => {
    const url = '/properties?status=ended';
    await open(['leasing.facility.list', 'leasing.party.list', 'leasing.property.create'], url);
    expect(TestBed.inject(Router).url).toBe(url);
    expect(root.querySelector('nav a[href="/properties"]')).toBeNull();
    expect(root.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.textContent).not.toContain('新增物業');
    expect(root.querySelector('app-list')).toBeNull();
  });

  it('shows create on an empty list when /me grants leasing.property.create', async () => {
    await open([list, 'leasing.property.create'], '/properties', [], {}, 0);
    expect(root.querySelector('[pageActions]')?.textContent).toContain('新增物業');
  });

  it('ignores party and row grants when /me omits leasing.property.create', async () => {
    const row = { ...firstPage[0], allowedActions: ['leasing.property.create'] };
    await open([list, 'leasing.party.list', 'leasing.party.create'], '/properties', [row], {}, 1);
    expect(root.textContent).not.toContain('新增物業');
  });

  it('places properties before facilities and opens the granted form URLs', async () => {
    await open([list, 'leasing.facility.list', 'leasing.property.create']);
    const group = root.querySelector('nav a[href="/properties"]')?.closest('[nz-submenu]');
    expect(group?.textContent).toContain('租賃');
    expect(Array.from(group!.querySelectorAll('a'), (a) => a.textContent.trim())).toEqual([
      '物業',
      '設施清單',
    ]);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await click('[pageActions]', '新增物業');
    await click('tbody button', '編輯');
    expect(navigate).toHaveBeenNthCalledWith(1, ['/properties', 'new'], {
      queryParamsHandling: 'preserve',
    });
    expect(navigate).toHaveBeenNthCalledWith(2, ['/properties', properties[0].id, 'edit'], {
      queryParamsHandling: 'preserve',
    });
    expect(TestBed.inject(Router).url).toBe('/properties');
    expect(root.querySelector('input[type=search], tbody a')).toBeNull();
  });

  it('hides create and the action column without grants even with global update', async () => {
    await open(
      [list, 'leasing.property.update'],
      '/properties',
      firstPage.map((item) => ({ ...item, allowedActions: [] })),
    );
    expect(root.querySelector('[pageActions],tbody button')).toBeNull();
    expect(root.querySelectorAll('th')).toHaveLength(4);
    expect(rows()).toHaveLength(20);
  });

  it('shows display names, full titles, status tags and row-granted edits', async () => {
    await open();
    expect(Array.from(root.querySelectorAll('th'), (th) => th.textContent.trim())).toEqual([
      '名稱',
      '地址',
      '房東',
      '狀態',
      '操作',
    ]);
    const cells = root.querySelectorAll<HTMLTableCellElement>('tbody tr:first-child td');
    for (const [index, length] of [50, 100, 50].entries()) {
      expect(cells[index].title).toHaveLength(length);
      expect(cells[index].textContent.trim()).toBe(cells[index].title);
      expect(cells[index].hasAttribute('nzEllipsis')).toBe(true);
    }
    expect(rows()[0][0]).toMatch(/^三和/);
    expect(rows()[1]).toEqual([
      '大安花園',
      '臺北市範例區花園路 8 號',
      '春和置業',
      '已結束代管',
      '',
    ]);
    expect(rows()[2]).toEqual([
      '山景大樓',
      '新北市範例區山景街 12 號',
      '山林開發',
      '代管中',
      '編輯',
    ]);
    expect(rows()[3][4]).toBe('');
    expect(rows()[4][4]).toBe('編輯');
    expect(cells[3].querySelector('.ant-tag-success')?.textContent.trim()).toBe('代管中');
    expect(root.querySelector('tbody tr:nth-child(2) nz-tag')?.textContent.trim()).toBe(
      '已結束代管',
    );
  });

  it('shows the empty list message without a filter', async () => {
    await open([list], '/properties', [], {}, 0);
    expect(root.textContent).toContain('尚無物業');
    expect(root.textContent).not.toContain('沒有符合條件的物業');
  });

  it('shows only the no-match message for an empty ended filter', async () => {
    await open([list], '/properties?status=ended', [], { status: 'ended' }, 0);
    expect(root.textContent).toContain('沒有符合條件的物業');
    expect(root.textContent).not.toContain('尚無物業');
  });

  it('pages through stroke order and reverses display names', async () => {
    await open();
    const first = rows();
    expect(first).toHaveLength(20);
    await click('.ant-pagination-next button');
    await answer(properties.slice(20), { page: '2' });
    expect(rows()).toHaveLength(6);
    const all = [...first, ...rows()];
    expect(all).toEqual([...all].sort((a, b) => a[0].localeCompare(b[0], 'zh-TW')));
    await click('.ant-pagination-prev button');
    await answer(firstPage);
    expect(rows()).toEqual(first);
    await click('th', '名稱');
    await answer([...properties].reverse().slice(0, 20), { sort: '-name' });
    expect(TestBed.inject(Router).url).toBe('/properties?sort=-name');
    expect(rows()).toEqual([...all].reverse().slice(0, 20));
    await click('th', '名稱');
    await answer(firstPage);
    expect(rows()).toEqual(first);
  });

  it('persists status and page and resets pagination when filtering', async () => {
    await open();
    await click('label', '代管中');
    await answer(managed.slice(0, 20), { status: 'managed' }, managed.length);
    await click('.ant-pagination-next button');
    await answer(managed.slice(20), { status: 'managed', page: '2' }, managed.length);
    const router = TestBed.inject(Router);
    expect(router.parseUrl(router.url).queryParams).toEqual({ page: '2', status: 'managed' });
    expect(rows().map((row) => row[3])).toEqual(['代管中', '代管中']);
    await click('label', '已結束代管');
    await answer(ended, { status: 'ended' }, ended.length);
    expect(router.url).toBe('/properties?status=ended');
    expect(rows().map((row) => row[3])).toEqual(Array(4).fill('已結束代管'));
    await click('label', '全部');
    await answer(firstPage);
    expect(router.url).toBe('/properties');
    expect(rows()).toHaveLength(20);
  });

  it('restores the filtered second page on direct entry', async () => {
    await open(
      [list],
      '/properties?status=managed&page=2',
      managed.slice(20),
      { page: '2', status: 'managed' },
      managed.length,
    );
    expect(rows().map((row) => row[0])).toEqual(['綠庭華廈', '樂居社區']);
  });

  it('restores all parameters and preserves server order', async () => {
    // Deliberately out of order to catch any client-side sorting.
    const items = [managed[0], managed[1]];
    await open(
      [list],
      '/properties?status=managed&page=2&sort=-name',
      items,
      { status: 'managed', page: '2', sort: '-name' },
      22,
    );
    expect(rows().map((row) => row[0])).toEqual(items.map((item) => item.displayName));
  });

  it('uses contract defaults for invalid query parameters', async () => {
    await open([list], '/properties?page=100001&sort=invalid&status=bad');
    expect(rows()).toHaveLength(20);
  });
});
