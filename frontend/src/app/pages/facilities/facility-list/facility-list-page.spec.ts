import { Location } from '@angular/common';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideLocationMocks } from '@angular/common/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';

import type { Facility, FacilityList } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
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
        provideLocationMocks(),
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

  it.each([true, false])(
    'shows the create link only with create permission (%s)',
    async (allowed) => {
      TestBed.inject(CurrentUser).load().subscribe();
      const allowedActions = ['leasing.facility.list'];
      if (allowed) allowedActions.push('leasing.facility.create');
      http.expectOne('/api/v1/me').flush({ allowedActions });
      await open('?q=冷氣');
      await answer([room]);
      expect(!!root.querySelector('a[href^="/facilities/new"]')).toBe(allowed);
    },
  );

  it('shows only the actions granted on each row, even for matching statuses', async () => {
    await open();
    await answer([
      { ...room, allowedActions: ['leasing.facility.rename', 'leasing.facility.deactivate'] },
      { ...room, id: '3', allowedActions: ['leasing.facility.rename'] },
      { ...shared, allowedActions: ['leasing.facility.restore'] },
    ]);
    const buttons = Array.from(root.querySelectorAll('tbody tr'), (row) =>
      Array.from(row.querySelectorAll('button'), (button) => button.textContent.trim()),
    );
    expect(buttons).toEqual([['改名', '停用'], ['改名'], ['恢復']]);
  });

  it.each([
    { verb: '停用', action: 'deactivate', item: room, status: 'inactive', label: '已停用' },
    { verb: '恢復', action: 'restore', item: shared, status: 'active', label: '使用中' },
  ] as const)(
    'posts $action only after confirmation and reloads the page',
    async ({ verb, action, item, status, label }) => {
      await open('?page=2');
      await answer([{ ...item, allowedActions: ['leasing.facility.' + action] }], 21);

      const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');

      async function prompt() {
        const trigger = root.querySelector<HTMLButtonElement>('tbody button')!;
        expect(trigger.textContent.trim()).toBe(verb);
        expect(trigger.classList).not.toContain('ant-btn-dangerous');
        trigger.click();
        await harness.fixture.whenStable();
        const dialog = document.querySelector('.ant-modal-confirm')!;
        expect(dialog.textContent).toContain(`確定要${verb} ${item.name} 嗎？`);
        expect(dialog.textContent).toContain('停用後不能再勾選這項設施，已勾選的不受影響');
        const ok = dialog.querySelector('button.ant-btn-primary')!;
        expect(ok.textContent.trim()).toBe(verb);
        expect(ok.classList).not.toContain('ant-btn-dangerous');
        http.expectNone(() => true);
        return (text: string) => {
          const buttons = Array.from(dialog.querySelectorAll('button'));
          buttons.find((button) => button.textContent.trim() === text)!.click();
        };
      }

      const cancel = await prompt();
      cancel('取消');
      await vi.waitFor(() => expect(document.querySelector('.ant-modal-confirm')).toBeNull());
      http.expectNone(() => true);

      const confirm = await prompt();
      confirm(verb);
      const req = http.expectOne({
        method: 'POST',
        url: `/api/v1/facilities/${item.id}/${action}`,
      });
      http.expectNone(() => true);
      const changed = { ...item, status };
      req.flush(changed);
      expect(success).toHaveBeenCalledWith(`已${verb} ${item.name}`);
      expect(await answer([changed], 21)).toEqual({ ...defaults, page: '2' });
      expect(cells('tbody nz-tag')).toEqual([label]);
    },
  );

  it('sends only the new name and reloads the filtered list after rename', async () => {
    await open('?category=room');
    await answer([{ ...room, allowedActions: ['leasing.facility.rename'] }]);
    root.querySelector<HTMLButtonElement>('tbody button')!.click();
    await harness.fixture.whenStable();
    const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!;
    const inputs = dialog.querySelectorAll('input');
    expect(inputs).toHaveLength(1);
    expect(inputs[0].value).toBe(room.name);
    const name = '分離式冷氣';
    inputs[0].value = name;
    inputs[0].dispatchEvent(new Event('input'));
    dialog.querySelector<HTMLButtonElement>('button.ant-btn-primary')!.click();
    const req = http.expectOne({ method: 'POST', url: '/api/v1/facilities/1/rename' });
    expect(req.request.body).toEqual({ name });
    req.flush({ ...room, name });
    expect(await answer([{ ...room, name }])).toEqual({ ...defaults, category: 'room' });
    expect(cells('td')[0]).toBe(name);
  });

  it('renders rows without action buttons or links and requests the next page', async () => {
    await open();
    expect(await answer([room, shared], 21)).toEqual(defaults);
    expect(cells('th')).toEqual(['名稱', '類別', '狀態']);
    expect(cells('td')).toEqual(['冷氣', '房間設備', '使用中', '冷氣機', '公共設施', '已停用']);
    expect(cells('tbody nz-tag')).toEqual(['使用中', '已停用']);
    expect(root.querySelector('tbody button, tbody a')).toBeNull();

    root.querySelector<HTMLElement>('.ant-pagination-next button')!.click();
    expect(await answer([shared], 21)).toEqual({ ...defaults, page: '2' });
    expect(TestBed.inject(Router).url).toBe('/facilities?page=2');
    expect(cells('td')).toEqual(['冷氣機', '公共設施', '已停用']);
  });

  it('replaces a page past the end with the last matching page in history', async () => {
    await open();
    await answer([room]);
    await open('?page=3&status=active');
    const pastEnd = await request();
    expect(pastEnd.request.params.get('page')).toBe('3');
    pastEnd.flush({ items: [], page: 3, pageSize: 20, total: 21 });
    expect(await answer([room], 21)).toEqual({ ...defaults, page: '2', status: 'active' });
    expect(TestBed.inject(Router).url).toBe('/facilities?page=2&status=active');
    const location = TestBed.inject(Location);
    location.back();
    expect(location.path()).toBe('/facilities');
  });

  it('stays on the requested page when nothing matches', async () => {
    await open('?page=3&q=missing');
    expect(await answer([])).toEqual({ ...defaults, page: '3', q: 'missing' });
    expect(TestBed.inject(Router).url).toBe('/facilities?page=3&q=missing');
    expect(root.textContent).toContain('沒有符合條件的設施');
  });

  it('keeps the largest page the contract allows', async () => {
    const page = '100000';
    await open('?page=' + page);
    expect(await answer([])).toEqual({ ...defaults, page });
  });

  it.each(['page=0', 'page=100001', 'pageSize=0', 'pageSize=101'])(
    'requests defaults for out-of-range %s',
    async (query) => {
      await open('?' + query);
      expect(await answer([])).toEqual(defaults);
    },
  );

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

    root.querySelector<HTMLButtonElement>('[listFilters] button:last-child')!.click();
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
