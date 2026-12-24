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

import { routes } from '../../../app.routes';

const list = 'leasing.party.list';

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

  async function open(allowedActions = [list], url = '/properties') {
    const navigation = harness.navigateByUrl(url);
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions });
    await navigation;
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
    await harness.fixture.whenStable();
  }

  it('keeps the forbidden URL and hides the menu and actions', async () => {
    const url = '/properties?status=ended';
    await open(['leasing.facility.list', 'leasing.property.create'], url);
    expect(TestBed.inject(Router).url).toBe(url);
    expect(root.querySelector('nav a[href="/properties"]')).toBeNull();
    expect(root.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.textContent).not.toContain('新增物業');
    expect(root.querySelector('app-list')).toBeNull();
  });

  it('places properties before facilities and leaves prototype buttons inert', async () => {
    await open([list, 'leasing.facility.list']);
    const group = root.querySelector('nav a[href="/properties"]')?.closest('[nz-submenu]');
    expect(group?.textContent).toContain('租賃');
    expect(Array.from(group!.querySelectorAll('a'), (a) => a.textContent.trim())).toEqual([
      '物業',
      '設施清單',
    ]);
    await click('[pageActions]', '新增物業');
    await click('tbody button', '編輯');
    expect(TestBed.inject(Router).url).toBe('/properties');
    expect(root.querySelector('input[type=search], tbody a')).toBeNull();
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

  it('pages through stroke order and reverses display names', async () => {
    await open();
    const first = rows();
    expect(first).toHaveLength(20);
    await click('.ant-pagination-next button');
    expect(rows()).toHaveLength(6);
    const all = [...first, ...rows()];
    expect(all).toEqual([...all].sort((a, b) => a[0].localeCompare(b[0], 'zh-TW')));
    await click('.ant-pagination-prev button');
    expect(rows()).toEqual(first);
    await click('th', '名稱');
    expect(rows()).toEqual([...all].reverse().slice(0, 20));
    await click('th', '名稱');
    expect(rows()).toEqual(first);
  });

  it('persists status and page and resets pagination when filtering', async () => {
    await open();
    await click('label', '代管中');
    await click('.ant-pagination-next button');
    const router = TestBed.inject(Router);
    expect(router.parseUrl(router.url).queryParams).toEqual({ page: '2', status: 'active' });
    expect(rows().map((row) => row[3])).toEqual(['代管中', '代管中']);
    await click('label', '已結束代管');
    expect(router.url).toBe('/properties?status=ended');
    expect(rows().map((row) => row[3])).toEqual(Array(4).fill('已結束代管'));
    await click('label', '全部');
    expect(router.url).toBe('/properties');
    expect(rows()).toHaveLength(20);
  });

  it('restores the filtered second page on direct entry', async () => {
    await open([list], '/properties?status=active&page=2');
    expect(rows().map((row) => row[0])).toEqual(['綠庭華廈', '樂居社區']);
  });
});
