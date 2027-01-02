import { Location } from '@angular/common';
import { provideLocationMocks } from '@angular/common/testing';
import {
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of } from 'rxjs';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { workbenchRoutes } from '../workbench.routes';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench lease and room tabs', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let http: HttpTestingController;
  let hold: boolean;
  let holdRows: boolean | 'filtered';
  let change: (lease: LeaseDetails) => void;
  const leaseRequest = () =>
    http.expectOne({ method: 'GET', url: '/api/v1/leases/' + page.selected()!.lease!.id });
  const root = () => harness.routeNativeElement!;
  const right = () => root().querySelector<HTMLElement>('app-grid-item:last-child')!;
  const text = () => right().textContent.replace(/\s+/g, ' ').trim();
  const url = () => TestBed.inject(Router).url;
  const stable = () => harness.fixture.whenStable();
  const title = () => right().querySelector('.ant-card-head-title')!.textContent.trim();
  const active = () => right().querySelector('[role=tab][aria-selected=true]')!.textContent.trim();
  const rows = () => [...root().querySelectorAll<HTMLElement>('[role=option]')];
  async function pick(number: string) {
    rows()
      .find((row) => row.textContent.startsWith(number))!
      .click();
    await stable();
  }
  async function tab(name: string) {
    [...right().querySelectorAll<HTMLElement>('[role=tab]')]
      .find((el) => el.textContent.trim() === name)!
      .click();
    await stable();
  }
  async function open(address = '/workbench') {
    page = await harness.navigateByUrl(address, PropertyWorkbenchPage);
    await stable();
  }

  const backend: HttpInterceptorFn = (req, next) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({ allowedActions: ['leasing.room.list', 'leasing.room.view'] });
    if (req.url === '/api/v1/workbench-rows') {
      if (holdRows === true || (holdRows === 'filtered' && req.params.has('view')))
        return next(req);
      const { json } = tabReplies['GET /api/v1/workbench-rows'](
        new URLSearchParams(req.params.toString()),
      );

      const q = req.params.get('q');
      if (q) {
        const items = json.items.filter((row) => row.lease?.tenantName.includes(q));
        return reply({ ...json, items, total: items.length });
      }
      return reply(json);
    }
    const replies: Record<string, unknown> = tabReplies;
    const response = replies[req.method + ' ' + req.url] as { json: unknown };
    if (req.url.startsWith('/api/v1/leases/')) {
      if (hold) return next(req);
      const detail = structuredClone(response.json as LeaseDetails);
      change(detail);
      return reply(detail);
    }
    if (!response) throw new Error(req.url);
    return reply(response.json);
  };

  beforeEach(async () => {
    hold = false;
    holdRows = false;
    change = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideLocationMocks(),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
    TestBed.inject(Router).setUpLocationChangeListener();
  });

  afterEach(() => http.verify());

  it('refreshes all three lists and the lease without clearing selection or scrolling', async () => {
    await open('/workbench?view=expiring');
    page.selectSearch('陳小華');
    await stable();
    await pick('A05');
    const list = root().querySelector<HTMLElement>('[role=listbox]')!;
    const selected = rows().find((row) => row.getAttribute('aria-selected') === 'true')!;
    const address = url();
    list.scrollTop = 72;
    holdRows = true;
    hold = true;
    const result = page.refresh();
    TestBed.tick();
    const requests = http.match((req) => req.url === '/api/v1/workbench-rows');
    expect(
      requests
        .map(({ request }) => request.params.get('view') ?? request.params.get('q') ?? 'all')
        .sort(),
    ).toEqual(['all', 'expiring', '陳小華']);
    const lease = leaseRequest();
    const check = () => {
      expect(root().querySelector('[role=listbox]')).toBe(list);
      expect(list.scrollTop).toBe(72);
      expect(list.querySelector('[aria-selected=true]')).toBe(selected);
      expect(selected.textContent).toContain('A05 陳小華');
      expect(url()).toBe(address);
      expect(root().querySelector('.ant-spin-spinning')).toBeNull();
      expect(root().textContent).not.toContain('正在讀取房間');
      expect(right().querySelector('app-collection-panel')).not.toBeNull();
    };
    check();
    expect(text()).toContain('2026-01-10 至 2027-01-09');
    holdRows = false;
    for (const pending of requests) {
      const { request } = pending;
      const { json } = tabReplies['GET /api/v1/workbench-rows'](
        new URLSearchParams(request.params.toString()),
      );
      if (request.params.has('q')) {
        const items = json.items.filter((row) => row.lease?.tenantName === '陳小華');
        pending.flush({ ...json, items, total: items.length });
      } else pending.flush(json);
    }
    const replies: Record<string, unknown> = tabReplies;
    const refreshed = structuredClone(
      (replies['GET ' + lease.request.url] as { json: LeaseDetails }).json,
    );
    refreshed.tenant.phones = ['0987-654-321'];
    lease.flush(refreshed);
    expect(await result).toBe(true);
    await stable();
    check();
    expect(right().querySelector('app-lease-data')?.textContent).toContain('0987-654-321');
  });

  it('queues a second refresh without clearing the list, showing loading or scrolling', async () => {
    await open('/workbench?view=expiring');
    await pick('A05');
    const list = root().querySelector('[role=listbox]')!;
    const selected = list.querySelector('[aria-selected=true]')!;
    const check = () => {
      harness.fixture.detectChanges();
      expect(root().querySelector('[role=listbox]')).toBe(list);
      expect(list.querySelector('[aria-selected=true]')).toBe(selected);
      expect(selected.textContent).toContain('A05 陳小華');
      expect(list.scrollTop).toBe(72);
      expect(root().textContent).not.toContain('正在讀取房間');
      expect(root().querySelector('.ant-spin-spinning')).toBeNull();
    };
    list.scrollTop = 72;
    holdRows = 'filtered';
    const filtered = () =>
      http.expectOne(
        (req) => req.url === '/api/v1/workbench-rows' && req.params.get('view') === 'expiring',
      );
    const earlier = page.refresh();
    TestBed.tick();
    const first = filtered();
    check();
    const later = page.refresh();
    TestBed.tick();
    check();
    expect(first.cancelled).toBe(false);
    http.expectNone((req) => req.params.has('view'));
    const { json } = tabReplies['GET /api/v1/workbench-rows'](
      new URLSearchParams('view=expiring&page=1'),
    );
    first.flush(json);
    const second = await vi.waitFor(filtered);
    check();
    second.flush(json);
    expect(await earlier).toBe(false);
    expect(await later).toBe(true);
    await stable();
    check();
  });

  it('keeps both sides and reports failure only after the last list finishes', async () => {
    const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
    const row = json.items.find((item) => item.room.number === 'A05')!;
    // A direct address has no clicked row to fall back to if the scope disappears.
    await open('/workbench?room=' + row.room.id);
    const list = root().querySelector('[role=listbox]')!;
    const before = text();
    const original = list.textContent;
    expect(title()).toContain('A05 陳小華');
    expect(before).toContain('2026-01-10 至 2027-01-09');
    list.scrollTop = 72;
    change = (lease) => {
      lease.tenant.phones = ['0987-654-321'];
    };
    holdRows = true;
    const finished = vi.fn();
    const result = page.refresh();
    void result.then(finished);
    const pending = http.expectOne((req) => req.url === '/api/v1/workbench-rows');
    await stable();
    expect(finished).not.toHaveBeenCalled();
    expect(text()).toBe(before);
    pending.flush({}, { status: 500, statusText: 'Error' });
    expect(await result).toBe(false);
    await stable();
    expect(root().querySelector('[role=listbox]')).toBe(list);
    expect(list.textContent).toBe(original);
    expect(list.scrollTop).toBe(72);
    expect(list.querySelector('[aria-selected=true]')?.textContent).toContain('A05 陳小華');
    expect(text()).toBe(before);
    expect(root().querySelector('.ant-alert-error')).toBeNull();
  });

  it('waits for search results even when the filtered list already failed', async () => {
    await open('/workbench?view=expiring');
    page.selectSearch('陳小華');
    await stable();
    await pick('A05');
    const before = text();
    const list = root().querySelector('[role=listbox]')!;
    const finished = vi.fn();
    holdRows = true;
    const result = page.refresh();
    void result.then(finished);
    const requests = http.match((req) => req.url === '/api/v1/workbench-rows');
    expect(requests).toHaveLength(3);
    const search = requests.find(({ request }) => request.params.has('q'))!;
    for (const pending of requests) {
      if (pending.request.params.has('view')) {
        pending.flush({}, { status: 500, statusText: 'Error' });
      } else if (pending !== search) {
        pending.flush({ items: [], page: 1, pageSize: 100, total: 0 });
      }
    }
    await stable();
    expect(finished).not.toHaveBeenCalled();
    expect(text()).toBe(before);
    search.flush({ items: [], page: 1, pageSize: 100, total: 0 });
    expect(await result).toBe(false);
    await stable();
    expect(root().querySelector('[role=listbox]')).toBe(list);
    expect(list.querySelector('[aria-selected=true]')?.textContent).toContain('A05 陳小華');
    expect(text()).toBe(before);
  });

  it('waits for the lease and discards changed rows when the lease fails', async () => {
    await open();
    await pick('A05');
    const before = text();
    const list = root().querySelector('[role=listbox]')!;
    const original = list.textContent;
    holdRows = true;
    hold = true;
    const finished = vi.fn();
    const result = page.refresh();
    void result.then(finished);
    http
      .expectOne((req) => req.url === '/api/v1/workbench-rows')
      .flush({ items: [], page: 1, pageSize: 100, total: 0 });
    await stable();
    expect(finished).not.toHaveBeenCalled();
    expect(list.textContent).toBe(original);
    leaseRequest().flush({}, { status: 500, statusText: 'Error' });
    expect(await result).toBe(false);
    await stable();
    expect(root().querySelector('[role=listbox]')).toBe(list);
    expect(list.textContent).toBe(original);
    expect(text()).toBe(before);
  });

  it('shows an error when refresh fails during the first lease load', async () => {
    hold = true;
    await open();
    rows()[4].click();
    await vi.waitFor(() => expect(text()).toContain('載入中'));
    const initial = leaseRequest();
    const result = page.refresh();
    expect(initial.cancelled).toBe(true);
    leaseRequest().flush(
      { type: 'about:blank', title: '無法讀取租約', status: 500, code: 'internal' },
      { status: 500, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
    );
    expect(await result).toBe(false);
    await stable();
    expect(right().querySelector('app-lease-data')?.textContent).toContain('無法讀取租約');
    expect(text()).not.toContain('載入中');
    expect(right().querySelector('.ant-spin-spinning')).toBeNull();
  });

  it('reports a failed lease refresh and keeps both panels intact', async () => {
    await open();
    await pick('A05');
    const before = text();
    expect(before).toContain('2026-01-10 至 2027-01-09');
    hold = true;
    const result = page.refresh();
    leaseRequest().flush({}, { status: 500, statusText: 'Error' });
    expect(await result).toBe(false);
    await stable();
    expect(text()).toBe(before);
    expect(right().querySelector('.ant-spin-spinning')).toBeNull();
  });

  it('cancels a stale refresh when another tenant is selected', async () => {
    await open();
    await pick('A05');
    hold = true;
    const result = page.refresh();
    const stale = leaseRequest();
    hold = false;
    await pick('A01');
    expect(stale.cancelled).toBe(true);
    expect(await result).toBe(false);
    expect(title()).toBe('和安大樓 A01 王小明');
    expect(text()).toContain('租約已於 2026-12-25 到期');
    expect(text()).not.toContain('2026-01-10 至 2027-01-09');
  });

  it('opens the lease, restores the room tab on reload and Back and omits defaults', async () => {
    await open();
    await pick('A05');
    expect(title()).toBe('和安大樓 A05 陳小華');
    expect(active()).toBe('租約');
    expect(url()).not.toContain('tab=');
    await tab('房間資料');
    const address = url();
    expect(address).toContain('tab=room');
    await harness.navigateByUrl('/workbench/rooms/new');
    await open(address);
    expect(active()).toBe('房間資料');
    expect(text()).toContain('冷氣、冰箱');
    await tab('租約');
    expect(url()).not.toContain('tab=');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(address));
    await stable();
    expect(active()).toBe('房間資料');
    await open(address.replace('tab=room', 'tab=unknown'));
    expect(active()).toBe('租約');
  });

  it('includes the selected lease in the edit link from a room-only address', async () => {
    const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
    const row = json.items.find((item) => item.room.number === 'A05')!;
    await open('/workbench?room=' + row.room.id);
    expect(active()).toBe('租約');
    await tab('房間資料');
    const link = right().querySelector<HTMLAnchorElement>('app-room-data + div a')!;
    const target = new URL(link.href);
    expect(target.pathname).toBe('/workbench/rooms/' + row.room.id + '/edit');
    expect(target.searchParams.get('room')).toBe(row.room.id);
    expect(target.searchParams.get('lease')).toBe(row.lease!.id);
    expect(target.searchParams.get('tab')).toBe('room');
  });

  it('places occupied room actions below the data and leaves the header free of buttons', async () => {
    await open();
    await pick('A05');
    await tab('房間資料');
    expect(title()).toBe('和安大樓 A05 陳小華');
    expect(right().querySelector('.ant-card-head :is(a,button)')).toBeNull();
    const actions = right().querySelectorAll('app-room-data + div [nz-button]');
    expect(Array.from(actions, (action) => action.textContent.trim())).toEqual(['編輯', '停用']);
  });

  it('shows only the lease menu in the header when void is allowed', async () => {
    change = (lease) => lease.allowedActions.push('leasing.lease.void');
    await open();
    await pick('A05');
    await tab('房間資料');
    expect(title()).toBe('和安大樓 A05 陳小華');
    expect(
      Array.from(right().querySelectorAll('.ant-card-head :is(a,button)'), (item) =>
        item.textContent.trim(),
      ),
    ).toEqual(['租約操作']);
  });

  it('keeps the expiry warning at the top of the lease tab only', async () => {
    await open();
    await pick('A01');
    expect(
      right().querySelector('app-lease-data > div > nz-alert:first-child')?.textContent,
    ).toContain('租約已於 2026-12-25 到期');
    await tab('房間資料');
    expect(right().querySelector('nz-alert')).toBeNull();
  });

  it('defaults vacant and inactive rooms to room data and keeps actions below it', async () => {
    await open();
    await pick('A10');
    expect(title()).toBe('和安大樓 A10');
    expect(active()).toBe('房間資料');
    expect(right().querySelector('.ant-card-head [nz-button]')).toBeNull();
    const actions = right().querySelector('app-room-data + div')!;
    expect(
      [
        ...actions.querySelectorAll('.ant-btn:not(.ant-btn-link, .ant-btn-primary, .ant-btn-sm)'),
      ].map((el) => el.textContent.trim()),
    ).toEqual(['編輯', '停用']);
    expect(actions.getAttribute('nzGap')).toBe('small');
    expect(actions.parentElement!.getAttribute('nzGap')).toBe('middle');
    await tab('租約');
    expect(url()).toContain('tab=lease');
    expect(text()).toContain('此房間目前沒有租約');
    await pick('A09');
    expect(active()).toBe('房間資料');
    expect(text()).toContain('恢復');
    expect(url()).not.toContain('tab=');
  });

  it('resets a retained selection on a filter or property change and resets on a new row', async () => {
    await open();
    await pick('A05');
    for (const select of [
      () => page.selectView('expiring'),
      () => page.selectProperty(page.selected()!.room.propertyId),
      () => page.selectSearch('陳小華'),
      () => page.selectSearch(''),
      () => page.selectRoom(page.left().items[0].id),
    ]) {
      await tab('房間資料');
      expect(url()).toContain('tab=room');
      select();
      await stable();
      expect(active()).toBe('租約');
      expect(url()).not.toContain('tab=');
    }
  });

  it.each([
    ['A05', '$11,600（已收 $11,600）'],
    ['A06', '$11,600（已收 $11,600）'],
    ['A01', '$11,600（未收）'],
    ['B01', '$11,600（未收）'],
    ['A07', '無'],
  ])('shows the deposit for %s', async (number, value) => {
    await open();
    await pick(number);
    expect(right().querySelectorAll('.ant-descriptions-item-content')[5].textContent.trim()).toBe(
      value,
    );
  });

  it.each([
    ['A01', '已到期', 'warning', '2026-12-25'],
    ['A02', '已到期', 'warning', '2026-11-28'],
    ['A03', '已到期', 'error', '2026-11-27'],
    ['B01', '已到期', 'error', '2026-08-30'],
    ['A04', '租用中', 'warning', ''],
    ['A06', '租用中', 'default', ''],
    ['A07', '租用中', 'default', ''],
    ['A08', '未開始', 'default', ''],
  ])('matches the status and warning for %s', async (number, status, color, end) => {
    await open();
    await pick(number);
    const tag = right().querySelector('nz-descriptions nz-tag')!;
    expect(tag.textContent.trim()).toBe(status);
    expect(tag.classList.contains('ant-tag-' + color)).toBe(true);
    if (end) expect(text()).toContain('租約已於 ' + end + ' 到期');
    else expect(right().querySelector('nz-alert')).toBeNull();
  });

  it('shows the deposit receipt date independently of the lease start', async () => {
    change = (detail) => {
      detail.deposit.receipts[0].receivedDate = '2026-01-08';
      detail.receipts.push({
        ...detail.deposit.receipts[0],
        kind: 'deposit',
        chargeId: detail.charges.find((charge) => charge.kind === 'deposit')!.id,
        recordedAt: '2026-01-09T02:00:00Z',
        isSettlement: false,
        allowedActions: [],
      });
    };
    await open();
    await pick('A05');
    expect(text()).toContain('2026-01-10 至 2027-01-09');
    expect(text()).toContain('$11,600（已收 $11,600）');
    await tab('繳款紀錄');
    const row = right().querySelector<HTMLTableRowElement>('app-receipt-history tbody tr')!;
    expect(row.cells[1].textContent.trim()).toBe('押金');
    expect(row.cells[0].textContent.trim()).toBe('2026-01-08');
  });

  it('uses supplied amounts, counts rent charges and shows only the masked ID', async () => {
    change = (detail) => {
      detail.monthlyRent = 7900;
      detail.amountDue = 12345;
      detail.rentTotalAmount = 81111;
      detail.rentCharges = detail.rentCharges.slice(0, 7);
    };
    await open();
    await pick('A05');
    expect(right().querySelector('app-lease-data > div')!.getAttribute('nzGap')).toBe('middle');
    for (const value of [
      '2026-01-10 至 2027-01-09',
      '月繳',
      '$7,900',
      '$12,345',
      '租金共 7 期，合計 $81,111',
      'A12*****89',
    ])
      expect(text()).toContain(value);
    expect(right().querySelector('nz-descriptions button')).toBeNull();
  });

  it('never derives the amount due or rent total from the charges', async () => {
    change = (detail) => {
      detail.rentCharges = detail.rentCharges
        .slice(0, 2)
        .map((charge) => ({ ...charge, amountDue: 111 }));
      detail.amountDue = 7654;
      detail.rentTotalAmount = 9876;
    };
    await open();
    await pick('A05');
    expect(right().querySelectorAll('.ant-descriptions-item-content')[4].textContent.trim()).toBe(
      '$7,654',
    );
    expect(text()).toContain('租金共 2 期，合計 $9,876');
  });

  it('shows a 50-character tenant, two phones and 240 periods', async () => {
    await open();
    await pick('A02');
    expect(title().split(' ').at(-1)).toHaveLength(50);
    expect(text()).toContain('0912-345-678、02-2345-6789');
    expect(text()).toContain('240 期，合計 $1,392,000');
  });

  it('displays only the final selection after rapid clicks', async () => {
    await open();
    await pick('A05');
    hold = true;
    rows()[1].click();
    await vi.waitFor(() => expect(text()).toContain('載入中'));
    const earlier = leaseRequest();
    expect(text()).not.toContain('2026-01-10 至 2027-01-09');
    hold = false;
    rows()[5].click();
    await stable();
    expect(earlier.cancelled).toBe(true);
    expect(title()).toBe('和安大樓 A06 何文清');
    expect(text()).toContain('$11,600（已收 $11,600）');
    expect(text()).not.toMatch(/2026-01-10 至 2027-01-09|240 期|陳小華/);
    expect(text()).toContain('2026-02-27 至 2027-02-26');
  });

  it.each([
    [0, '載入中'],
    [500, '無法讀取租約'],
    [403, '您沒有檢視此頁的權限'],
    [404, '找不到此租約'],
  ] as const)('keeps room data usable during %i', async (status, message) => {
    hold = true;
    await open();
    rows()[4].click();
    await vi.waitFor(() => expect(text()).toContain('載入中'));
    const request = leaseRequest();
    if (status) {
      request.flush(
        { type: 'about:blank', title: status === 403 ? '禁止' : message, status, code: 'internal' },
        {
          status,
          statusText: 'Error',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await stable();
    }
    expect(text()).toContain(message);
    await tab('房間資料');
    expect(text()).toContain('冷氣、冰箱');
    expect(right().querySelector('app-panel:last-child')!.textContent).not.toContain(message);
  });
});
