import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import type { Facility, FacilityList } from '../../../api/generated/client/model';
import { FacilityListPage } from './facility-list-page';

const room: Facility = {
  id: '1',
  name: '冷氣',
  category: 'room',
  status: 'active',
  allowedActions: [],
};
const shared: Facility = {
  id: '2',
  name: '冷氣機',
  category: 'public',
  status: 'inactive',
  allowedActions: [],
};
const defaults = { page: '1', pageSize: '20', sort: 'default' };

describe('FacilityListPage', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;
  let root: HTMLElement;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [{ path: 'facilities', component: FacilityListPage }],
          withComponentInputBinding(),
        ),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  async function open(query = '') {
    await harness.navigateByUrl('/facilities' + query);
    root = harness.routeNativeElement!;
  }

  async function request() {
    return vi.waitFor(() =>
      http.expectOne((r) => r.method === 'GET' && r.url === '/api/v1/facilities'),
    );
  }

  async function answer(items: Facility[], total = items.length) {
    const req = await request();
    const params = req.request.params;
    const page = Number(params.get('page'));
    const pageSize = Number(params.get('pageSize'));
    req.flush({ items, page, pageSize, total } satisfies FacilityList);
    await harness.fixture.whenStable();
    return Object.fromEntries(params.keys().map((key) => [key, params.get(key)]));
  }

  function cells(selector: string) {
    return Array.from(root.querySelectorAll(selector), (cell) => cell.textContent.trim());
  }

  it('renders both categories in response order without row actions and requests the next page', async () => {
    await open();
    expect(await answer([room, shared], 21)).toEqual(defaults);
    expect(cells('th')).toEqual(['名稱', '清單', '狀態']);
    expect(cells('td')).toEqual(['冷氣', '房間設備', '使用中', '冷氣機', '公共設施', '已停用']);
    expect(cells('tbody nz-tag')).toEqual(['使用中', '已停用']);
    expect(root.querySelector('tbody button, tbody a')).toBeNull();

    root.querySelector<HTMLElement>('.ant-pagination-next button')!.click();
    expect(await answer([shared], 21)).toEqual({ ...defaults, page: '2' });
    expect(TestBed.inject(Router).url).toBe('/facilities?page=2');
    expect(cells('td')).toEqual(['冷氣機', '公共設施', '已停用']);
  });

  it('sends all URL conditions and renders the inactive tag', async () => {
    const params = {
      page: '2',
      pageSize: '1',
      sort: '-name',
      category: 'public',
      status: 'inactive',
      q: '冷氣',
    };
    await open('?' + new URLSearchParams(params));
    expect(await answer([shared], 2)).toEqual(params);
    expect(cells('tbody nz-tag')).toEqual(['已停用']);
  });

  it('rejects unsupported sorting and switches between name orders', async () => {
    await open('?sort=category');
    expect(await answer([room])).toEqual(defaults);
    const name = root.querySelector<HTMLElement>('th')!;
    name.click();
    expect(await answer([room])).toEqual({ ...defaults, sort: 'name' });
    name.click();
    expect(await answer([room])).toEqual({ ...defaults, sort: '-name' });
  });

  it('searches within the selected category and status and clears all conditions', async () => {
    await open('?category=room&status=active');
    const filters = { ...defaults, category: 'room', status: 'active' };
    expect(await answer([room])).toEqual(filters);
    const input = root.querySelector<HTMLInputElement>('input[type="search"]')!;
    input.value = ' 冷氣 ';
    input.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter' }));
    expect(await answer([room])).toEqual({ ...filters, q: '冷氣' });

    root.querySelector<HTMLButtonElement>('[listFilters] > button:last-child')!.click();
    expect(await answer([room, shared])).toEqual(defaults);
    expect(input.value).toBe('');
    expect(TestBed.inject(Router).url).toBe('/facilities');
  });

  it('returns to page one when selecting 已停用 and shows the empty state', async () => {
    await open('?page=2');
    await answer([room], 21);
    const inactive = Array.from(root.querySelectorAll('label')).find((label) =>
      label.textContent.includes('已停用'),
    );
    inactive!.click();
    expect(await answer([])).toEqual({ ...defaults, status: 'inactive' });
    expect(TestBed.inject(Router).url).toBe('/facilities?status=inactive');
    expect(root.textContent).toContain('沒有符合條件的設施');
  });

  it.each([
    [500, '系統發生錯誤'],
    [403, '您沒有檢視此頁的權限'],
  ] as const)('keeps filters and replaces the table on %s', async (status, message) => {
    await open();
    (await request()).flush(null, { status, statusText: 'Error' });
    await harness.fixture.whenStable();
    expect(root.querySelector('[listFilters]')).not.toBeNull();
    expect(root.querySelector('nz-table')).toBeNull();
    expect(root.textContent).toContain(message);
  });
});
