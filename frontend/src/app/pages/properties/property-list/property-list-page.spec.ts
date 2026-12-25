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

  const remove = 'leasing.property.delete';
  const item = {
    ...managed[0],
    displayName: '幸福大樓',
    allowedActions: ['leasing.property.update', 'leasing.property.end', remove],
  };
  const path = '/api/v1/properties/' + item.id;

  async function confirm(verb: string) {
    await click('tbody button', verb);
    await harness.fixture.whenStable();
    const dialog = document.querySelector('[role=dialog]')!;
    expect(dialog.textContent).toContain(`確定要${verb} 幸福大樓 嗎？`);
    const ok = dialog.querySelector<HTMLButtonElement>('button.ant-btn-primary')!;
    expect(ok.textContent.trim()).toBe(verb);
    ok.click();
  }

  it('shows the blocking reason only on the affected row and hides staff deletion', async () => {
    const reason = '此物業仍有房間，無法刪除。';
    const staff = { ...item, allowedActions: ['leasing.property.update', 'leasing.property.end'] };
    const blocked = {
      ...managed[1],
      allowedActions: [],
      blockedActions: [{ action: remove, reason }],
    };
    await open([list], '/properties', [staff, blocked], {}, 2);
    const [first, second] = root.querySelectorAll('tbody tr');
    expect(Array.from(first.querySelectorAll('button'), (b) => b.textContent.trim())).toEqual([
      '編輯',
      '結束代管',
    ]);
    expect(first.textContent).not.toContain(reason);
    const button = second.querySelector('[aria-disabled=true]')!;
    expect(button.getAttribute('aria-label')).toBe('刪除');
    expect(document.getElementById(button.getAttribute('aria-describedby')!)?.textContent).toBe(
      reason,
    );
    expect(second.querySelector('button')?.disabled).toBe(true);
  });

  it.each([
    ['結束代管', 'end', 'managed'],
    ['恢復代管', 'restore', 'ended'],
    ['刪除', 'delete', 'managed'],
  ] as const)('confirms %s and reloads the same filtered page', async (verb, action, status) => {
    const query = { page: '2', status, sort: '-name' };
    const url = '/properties?page=2&status=' + status + '&sort=-name';
    const row = { ...item, status, allowedActions: ['leasing.property.' + action] };
    const other = { ...managed[1], status };
    await open([list], url, [row, other], query, 22);
    await confirm(verb);
    const request = http.expectOne(
      action === 'delete'
        ? { method: 'DELETE', url: path }
        : { method: 'POST', url: path + '/' + action },
    );
    request.flush(null, { status: action === 'delete' ? 204 : 200, statusText: 'OK' });
    await answer([other], query, 21);
    expect(TestBed.inject(Router).url).toBe(url);
    expect(document.body.textContent).toContain(`已${verb} 幸福大樓`);
    expect(rows()).toHaveLength(1);
    expect(rows()[0][0]).toBe(other.displayName);
  });

  it('returns to the previous filtered page after deleting its only remaining successor', async () => {
    const query = { status: 'managed', page: '2', sort: '-name' };
    await open([list], '/properties?page=2&status=managed&sort=-name', [item], query, 21);
    await confirm('刪除');
    http
      .expectOne({ method: 'DELETE', url: path })
      .flush(null, { status: 204, statusText: 'No Content' });
    // The fixture only stabilizes after the follow-up request for page one.
    const emptyPage = await vi.waitFor(() =>
      http.expectOne((r) => r.method === 'GET' && r.url === '/api/v1/properties'),
    );
    expect(emptyPage.request.params.get('page')).toBe('2');
    expect(emptyPage.request.params.get('status')).toBe('managed');
    expect(emptyPage.request.params.get('sort')).toBe('-name');
    expect(emptyPage.request.params.get('pageSize')).toBe('20');
    emptyPage.flush({ items: [], total: 20, page: 2, pageSize: 20 } satisfies PropertyList);
    await answer(managed.slice(1, 21).reverse(), { status: 'managed', sort: '-name' }, 20);
    expect(TestBed.inject(Router).url).toBe('/properties?status=managed&sort=-name');
    expect(rows()).toHaveLength(20);
  });

  it('keeps the list unchanged and shows the backend refusal', async () => {
    await open([list], '/properties', [item], {}, 1);
    const before = rows();
    await confirm('結束代管');
    const title = '無法結束代管，請稍後再試。';
    http.expectOne({ method: 'POST', url: path + '/end' }).flush(
      { type: 'about:blank', title, status: 409, code: 'conflict' },
      {
        status: 409,
        statusText: 'Conflict',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    await harness.fixture.whenStable();
    expect(document.body.textContent).toContain(title);
    expect(rows()).toEqual(before);
  });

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

  it.each([true, false])('links names to the workbench only with room access (%s)', async (can) => {
    await open(can ? [list, 'leasing.room.list'] : [list]);
    const cells = Array.from(root.querySelectorAll<HTMLElement>('tbody td:first-child'));
    const links = cells.map((cell) => cell.querySelector('a')?.getAttribute('href') ?? null);
    expect(links).toEqual(firstPage.map(({ id }) => (can ? `/workbench?property=${id}` : null)));
    expect(root.querySelectorAll('tbody a')).toHaveLength(can ? 20 : 0);
    // The longest name is still cut by the cell and complete in its title.
    expect(cells[0].hasAttribute('nzEllipsis')).toBe(true);
    expect(cells[0].title).toHaveLength(50);
    expect(cells[0].textContent.trim()).toBe(cells[0].title);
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
