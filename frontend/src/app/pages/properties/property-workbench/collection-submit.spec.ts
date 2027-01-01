import { Location } from '@angular/common';
import { provideLocationMocks } from '@angular/common/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import {
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  NavigationCancel,
  Router,
  provideRouter,
  withComponentInputBinding,
} from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { filter, firstValueFrom, of } from 'rxjs';
import { addDeposit, collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { CreateReminder } from '../../../core/create-reminder';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench receipt submission', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let http: HttpTestingController;
  let lease: LeaseDetails;
  let removed: boolean;
  let refreshed: () => Promise<boolean>;
  const stable = () => harness.fixture.whenStable();
  const root = () => harness.routeNativeElement!;
  const panel = () => root().querySelector('app-collection-panel')!;
  const field = (selector: string) => panel().querySelector<HTMLInputElement>(selector)!;
  const confirm = () => field('button[type=submit]');
  const button = (text: string) =>
    [...panel().querySelectorAll('button')].find((b) => b.textContent.trim() === text)!;
  const path = () => '/api/v1/leases/' + lease.id;
  const read = () => http.expectOne({ method: 'GET', url: path() });
  const post = () => http.expectOne({ method: 'POST', url: path() + '/receipts' });
  const backend: HttpInterceptorFn = (req, next) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({
        allowedActions: ['leasing.room.list', 'leasing.room.view', 'leasing.lease.view'],
      });
    if (req.url === '/api/v1/workbench-rows') {
      const { json } = tabReplies['GET /api/v1/workbench-rows'](
        new URLSearchParams(req.params.toString()),
      );
      if (removed && req.params.get('view') === 'expiring') {
        const items = json.items.filter((item) => item.room.id !== lease.room.id);
        return reply({ ...json, items, total: items.length });
      }
      return reply(json);
    }
    if (req.url.startsWith(path())) return next(req);
    const replies: Record<string, unknown> = tabReplies;
    return reply((replies['GET ' + req.url] as { json: unknown }).json);
  };

  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-03-10T04:00:00Z'));
    lease = collectionLease();
    removed = false;
    TestBed.configureTestingModule({
      providers: [
        provideLocationMocks(),
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
    page = await harness.navigateByUrl('/workbench?view=expiring', PropertyWorkbenchPage);
    const refresh = vi.spyOn(page, 'refresh');
    refreshed = () => refresh.mock.results.at(-1)!.value;
    await stable();
  });

  afterEach(() => {
    vi.useRealTimers();
    http.verify();
  });

  async function open() {
    page.selectRoom(page.left().items.find((item) => item.text.startsWith('A05'))!.id);
    await stable();
    read().flush(structuredClone(lease));
    await stable();
  }
  async function enter(selector: string, value: string) {
    const el = field(selector);
    el.value = value;
    el.dispatchEvent(new Event('input'));
    await stable();
  }
  function fail(req: TestRequest, status = 500, code = 'internal') {
    req.flush(
      { type: 'about:blank', title: '無法記錄收款', status, code },
      { status, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
    );
  }
  const limitMessage = '金額超過未收金額，請重新確認';
  function refuse(req: TestRequest) {
    const code = 'leasing.receipt_exceeds_outstanding';
    req.flush(
      {
        type: 'about:blank',
        title: limitMessage,
        status: 409,
        code,
        operationRefused: true,
        errors: [{ field: 'items[0].amount', code, message: limitMessage }],
      },
      {
        status: 409,
        statusText: 'Conflict',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
  }

  function expectRefusal() {
    expect(panel().textContent.split(limitMessage)).toHaveLength(2);
    expect(
      panel().querySelector('nz-alert + form')?.previousElementSibling?.textContent.trim(),
    ).toBe(limitMessage);
  }

  function accept(req: TestRequest) {
    req.flush({
      receipts: req.request.body.items.map((item: object, i: number) => ({
        ...item,
        id: String(i),
      })),
      allowedActions: [],
    });
    TestBed.tick();
  }
  function paid(count: number) {
    for (const c of lease.charges.slice(0, count)) {
      c.outstandingAmount = 0;
      c.receivedAmount = c.amountDue;
      c.status = 'paid';
    }
  }
  async function unknown() {
    await open();
    await enter('#amount-0', '3000');
    confirm().click();
    const first = post();
    fail(first);
    await stable();
    expect(panel().textContent).toContain('無法確認是否已儲存');
    expect(confirm()).toBeNull();
    expect(field('#amount-0').disabled).toBe(true);
    return first.request;
  }

  describe('receipt switching', () => {
    const searchBox = () => root().querySelector<HTMLInputElement>('input[type=search]')!;
    const selectedRoom = () => root().querySelector('[role=option][aria-selected=true]');
    const otherRoom = () =>
      [...root().querySelectorAll<HTMLElement>('[role=option]')].find((item) =>
        item.textContent.includes('A06'),
      )!;
    const warning = vi.fn();
    let url: string;

    beforeEach(() => {
      // jsdom lacks the scrolling API used by the property dropdown.
      if (!HTMLElement.prototype.scrollTo) {
        Object.defineProperty(HTMLElement.prototype, 'scrollTo', {
          configurable: true,
          value: vi.fn(),
        });
        onTestFinished(() => {
          Reflect.deleteProperty(HTMLElement.prototype, 'scrollTo');
        });
      }
      warning.mockClear();
      vi.spyOn(TestBed.inject(NzMessageService), 'warning').mockImplementation(warning);
    });

    async function search(value: string) {
      searchBox().value = value;
      searchBox().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
      await stable();
    }

    async function submit(pending = false, withSearch = false) {
      await open();
      if (withSearch) await search('A');
      await enter('#amount-0', '3000');
      url = TestBed.inject(Router).url;
      confirm().click();
      const request = post();
      if (!pending) fail(request);
      await stable();
      return request;
    }

    function unchanged() {
      expect(TestBed.inject(Router).url).toBe(url);
      expect(TestBed.inject(Location).path()).toBe(url);
      expect(selectedRoom()?.textContent).toContain('A05');
      expect(page.selected()?.lease?.id).toBe(lease.id);
      expect(field('#amount-0').value).toBe('3000');
      expect(field('#amount-0').disabled).toBe(true);
    }

    function blocked(pending = false) {
      unchanged();
      expect(warning).toHaveBeenCalledExactlyOnceWith(
        pending ? '正在儲存，請稍候' : '請先確認這筆是否已儲存',
      );
    }

    for (const pending of [false, true]) {
      const state = pending ? 'saving' : 'unknown';
      it('blocks room selection while ' + state, async () => {
        await submit(pending);
        otherRoom().click();
        await stable();
        blocked(pending);
      });

      it('blocks Back and keeps search while ' + state, async () => {
        await submit(pending, true);
        const router = TestBed.inject(Router);
        router.setUpLocationChangeListener();
        const cancelled = firstValueFrom(
          router.events.pipe(filter((e) => e instanceof NavigationCancel)),
        );
        TestBed.inject(Location).back();
        await cancelled;
        await stable();
        blocked(pending);
        expect(searchBox().value).toBe('A');
        expect(page.search()).toBe('A');
      });
    }

    it('restores search while unknown', async () => {
      await submit(false, true);
      await search('A06');
      blocked();
      expect(searchBox().value).toBe('A');
      expect(page.search()).toBe('A');
    });

    it('restores the filter while unknown', async () => {
      await submit();
      [...root().querySelectorAll<HTMLElement>('.ant-segmented-item')]
        .find((button) => button.textContent.trim() === '空房')!
        .click();
      await stable();
      blocked();
      expect(root().querySelector('.ant-segmented-item-selected')?.textContent).toContain('快到期');
    });

    it('blocks filter arrow keys while unknown', async () => {
      await submit();
      const selected = root().querySelector<HTMLInputElement>('nz-segmented input:checked')!;
      selected.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowRight', keyCode: 39, bubbles: true }),
      );
      await stable();
      blocked();
      expect(root().querySelector('nz-segmented input:checked')).toBe(selected);
    });

    it('restores the property while unknown', async () => {
      await submit();
      root().querySelector<HTMLElement>('.ant-select-selector')!.click();
      await stable();
      const option = [...document.querySelectorAll<HTMLElement>('nz-option-item')].find(
        (item) => item.textContent.trim() !== '全部物業',
      )!;
      // The delayed CDK scroll can outlive the prototype stub.
      const viewport = option.closest('cdk-virtual-scroll-viewport');
      if (viewport) Object.defineProperty(viewport, 'scrollTo', { value: vi.fn() });
      option.click();
      await stable();
      blocked();
      expect(root().querySelector('.ant-select-selection-item')?.textContent.trim()).toBe(
        '全部物業',
      );
    });

    it('follows the property URL after a blocked selection', async () => {
      await submit();
      const property = page.options().find((item) => item.value === lease.room.propertyId)!;
      root().querySelector<HTMLElement>('.ant-select-selector')!.click();
      await stable();
      const option = [...document.querySelectorAll<HTMLElement>('nz-option-item')].find(
        (item) => item.textContent.trim() === property.label,
      )!;
      option.click();
      await stable();
      blocked();
      const selected = () => root().querySelector('.ant-select-selection-item')?.textContent.trim();
      expect(selected()).toBe('全部物業');

      button('重新讀取確認').click();
      read().flush(lease);
      expect(await refreshed()).toBe(true);
      await stable();
      await harness.navigateByUrl('/workbench?view=expiring&property=' + property.value);
      await stable();
      expect(page.propertyId()).toBe(property.value);
      expect(selected()).toBe(property.label);
    });

    it('returns to the default tab when reselecting a room without a pending receipt', async () => {
      await open();
      const router = TestBed.inject(Router);
      const original = router.url;
      const activeTab = () =>
        root().querySelector('[role=tab][aria-selected=true]')?.textContent.trim();
      root().querySelectorAll<HTMLElement>('[role=tab]')[2].click();
      await stable();
      expect(activeTab()).toBe('房間資料');
      expect(router.url).toContain('tab=room');

      (selectedRoom() as HTMLElement).click();
      await stable();
      expect(activeTab()).toBe('租約');
      expect(router.url).toBe(original);
      expect(warning).not.toHaveBeenCalled();
    });

    it('ignores the current room, active filter and filter background while unknown', async () => {
      await submit();
      const filter = root().querySelector<HTMLElement>('nz-segmented')!;
      const active = filter.querySelector<HTMLElement>('[aria-selected=true]')!;
      (selectedRoom() as HTMLElement).click();
      active.click();
      filter.click();
      await stable();
      unchanged();
      expect(filter.querySelector('[aria-selected=true]')).toBe(active);
      expect(warning).not.toHaveBeenCalled();
    });

    it('keeps the active tab while unknown', async () => {
      await submit();
      root().querySelectorAll<HTMLElement>('[role=tab]')[1].click();
      await stable();
      blocked();
      expect(root().querySelector('[role=tab][aria-selected=true]')?.textContent.trim()).toBe(
        '租約',
      );
    });

    it('blocks another lease while unknown', async () => {
      lease.otherLeases = [
        {
          id: '0193f0a0-0000-7000-8000-000000001182',
          tenantName: '林美月',
          startDate: '2024-01-01',
          endDate: '2024-12-31',
          status: 'expired',
        },
      ];
      await submit();
      const view = root().querySelector<HTMLButtonElement>(
        'app-lease-data app-row-actions button',
      )!;
      view.click();
      await stable();
      blocked();
      expect(view.isConnected).toBe(true);
    });

    it('warns before unloading while unknown', async () => {
      await submit();
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      expect(event.defaultPrevented).toBe(true);
      unchanged();
    });

    it('confirms leaving the workbench while unknown', async () => {
      await submit();
      const leave = vi.spyOn(window, 'confirm').mockReturnValue(false);
      expect(await TestBed.inject(Router).navigateByUrl('/workbench/rooms/new')).toBe(false);
      expect(leave).toHaveBeenCalledWith('無法確認這筆是否已儲存，仍要離開此頁面嗎？');
      unchanged();
    });

    it('allows switching immediately after refusal', async () => {
      const request = await submit(true);
      refuse(request);
      await stable();
      const refresh = read();
      otherRoom().click();
      await stable();
      expect(selectedRoom()?.textContent).toContain('A06');
      expect(warning).not.toHaveBeenCalled();
      if (!refresh.cancelled) refresh.flush(lease);
    });

    it('allows switching immediately after success', async () => {
      accept(await submit(true));
      await stable();
      const refresh = read();
      otherRoom().click();
      await stable();
      expect(selectedRoom()?.textContent).toContain('A06');
      expect(warning).not.toHaveBeenCalled();
      if (!refresh.cancelled) refresh.flush(lease);
    });

    it('allows switching from paid and vacant rooms', async () => {
      paid(lease.charges.length);
      await open();
      expect(panel().textContent).toContain('此租約沒有未收款項');
      await search('A');
      page.selectRoom(page.left().items.find((item) => item.text.startsWith('A10'))!.id);
      await stable();
      expect(root().textContent).toContain('此房間目前沒有租約');
      otherRoom().click();
      await stable();
      expect(selectedRoom()?.textContent).toContain('A06');
      expect(warning).not.toHaveBeenCalled();
    });

    it('allows switching with an unsubmitted draft', async () => {
      await open();
      await enter('#amount-0', '3000');
      otherRoom().click();
      await stable();
      expect(selectedRoom()?.textContent).toContain('A06');
      expect(warning).not.toHaveBeenCalled();
    });
  });
  it.each([
    ['#amount-0', '', '請填寫金額'],
    ['#amount-0', '0', '金額須為大於 0 的整數'],
    ['#amount-0', '5801', '最多可收 $5,800'],
    ['#received', '', '請填寫收款日期'],
    ['#received', '2026-03-11', '收款日期不可晚於今天'],
  ])('rejects %s = "%s" before posting', async (selector, value, message) => {
    await open();
    await enter(selector, value);
    confirm().click();
    await stable();
    expect(field(selector).closest('nz-form-control')!.textContent).toContain(message);
    expect(document.activeElement).toBe(field(selector));
  });

  it('shows both errors and focuses the first invalid field', async () => {
    await open();
    await enter('#amount-1', '0');
    await enter('#received', '');
    confirm().click();
    await stable();
    expect(panel().textContent).toContain('請填寫收款日期');
    expect(panel().textContent).toContain('金額須為大於 0 的整數');
    expect(document.activeElement).toBe(field('#amount-1'));
  });

  it('requires a selection and omits zero from the label', async () => {
    await open();
    for (const id of ['#select-charge', '#charge-1', '#charge-2']) field(id).click();
    await stable();
    expect(confirm().textContent.trim()).toBe('確認收款');
    confirm().click();
    await stable();
    expect(panel().textContent).toContain('請勾選要收款的項目');
    expect(document.activeElement).toBe(field('#select-charge'));
    field('#charge-2').click();
    await stable();
    expect(panel().textContent).not.toContain('請勾選要收款的項目');
  });

  it('does not offer confirmation without the charge action', async () => {
    lease.charges.forEach((c) => (c.allowedActions = []));
    await open();
    expect(confirm()).toBeNull();
  });

  it('checks today again at Taipei midnight', async () => {
    await open();
    await enter('#received', '2026-03-11');
    vi.setSystemTime(new Date('2026-03-10T16:00:00Z'));
    confirm().click();
    expect(post().request.body.receivedDate).toBe('2026-03-11');
  });

  it('posts only selected parsed amounts once and locks until refresh completes', async () => {
    await open();
    expect(confirm().textContent.trim()).toBe('確認收款 $17,400');
    field('#charge-1').click();
    field('[nzValue="現金"]').click();
    await enter('#amount-0', '5,800');
    await enter('#amount-2', '５８００');
    await enter('#received', '2026-03-01');
    expect(confirm().textContent.trim()).toBe('確認收款 $11,600');
    confirm().click();
    confirm().click();
    const req = post();
    expect(req.request.body).toEqual({
      method: 'cash',
      receivedDate: '2026-03-01',
      items: [
        { chargeId: lease.charges[0].id, amount: 5800 },
        { chargeId: lease.charges[2].id, amount: 5800 },
      ],
    });
    await stable();
    expect(confirm().disabled).toBe(true);
    accept(req);
    await stable();
    expect(confirm().disabled).toBe(true);
    confirm().click();
    http.expectNone((r) => r.method === 'POST');
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(confirm().disabled).toBe(false);
    expect(field('#received').value).toBe('2026-03-10');
    expect(field('#charge-1').checked).toBe(true);
    expect(field('[nzValue="匯款"] input').checked).toBe(true);
  });

  it('refreshes both panels and keeps the tenant after leaving the filtered list', async () => {
    await open();
    button('顯示下一期').click();
    await stable();
    expect(panel().querySelectorAll('tbody tr')).toHaveLength(5);
    confirm().click();
    removed = true;
    accept(post());
    paid(3);
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(page.left().items.some((i) => i.text.startsWith('A05'))).toBe(false);
    expect(root().querySelector('app-lease-data')!.textContent).toContain('已收 3 筆');
    expect(panel().querySelector('nz-alert')!.textContent.trim()).toBe('已收 A05 陳小華 $17,400');
    expect(panel().querySelectorAll('tbody tr')).toHaveLength(1);
    page.selectRoom(page.left().items.find((item) => item.text.startsWith('A06'))!.id);
    await stable();
    expect(root().textContent).not.toContain('已收 A05');
  });

  it('shows remaining due rent and deposit without including future rent', async () => {
    addDeposit(lease);
    await open();
    field('#select-charge').click();
    field('#charge-3').click();
    confirm().click();
    accept(post());
    paid(2);
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(panel().textContent).toContain(
      '已收 A05 陳小華 $11,600，尚有租金 $5,800、押金 $11,600 未收',
    );
  });

  it('shows the returned total before refresh and adds only the refreshed balance', async () => {
    await open();
    confirm().click();
    accept(post());
    await stable();
    expect(panel().querySelector('nz-alert')!.textContent.trim()).toBe('已收 A05 陳小華 $17,400');
    expect(confirm().disabled).toBe(true);
    addDeposit(lease);
    paid(3);
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(panel().textContent).toContain('已收 A05 陳小華 $17,400，尚有押金 $11,600 未收');
    expect(confirm().disabled).toBe(false);
  });

  it('retries the read alone after a confirmed receipt', async () => {
    await open();
    await enter('#amount-0', '3000');
    confirm().click();
    accept(post());
    fail(read());
    expect(await refreshed()).toBe(false);
    await stable();
    expect(panel().textContent).toContain('已收款，但畫面更新失敗。');
    expect(panel().textContent).not.toMatch(/收款失敗|無法記錄收款/);
    expect(panel().querySelector('.ant-alert-error')).toBeNull();
    expect(confirm()).toBeNull();
    button('重新讀取').click();
    lease.charges[0].receivedAmount = 3000;
    lease.charges[0].outstandingAmount = 2800;
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(panel().textContent).toContain('已收 A05 陳小華 $14,600，尚有租金 $14,400 未收');
    expect(field('#amount-0').value).toBe('2800');
    expect(confirm().disabled).toBe(false);
  });

  it('preserves submitted defaults on refusal even when the balance shrinks', async () => {
    await open();
    confirm().click();
    const req = post();
    expect(req.request.body.items[0]).toEqual({ chargeId: lease.charges[0].id, amount: 5800 });
    refuse(req);
    await stable();
    lease.charges[0].receivedAmount = 2000;
    lease.charges[0].outstandingAmount = 3800;
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expectRefusal();
    expect(field('#amount-0').value).toBe('5800');
    expect(field('#amount-0').closest('nz-form-control')!.textContent).toContain('最多可收 $3,800');
    http.expectNone((req) => req.method === 'POST');
  });

  it('keeps a refused default across a second refresh with a lower balance', async () => {
    await open();
    confirm().click();
    const req = post();
    expect(req.request.body.items[0]).toEqual({ chargeId: lease.charges[0].id, amount: 5800 });
    refuse(req);
    await stable();
    read().flush(structuredClone(lease));
    expect(await refreshed()).toBe(true);
    await stable();
    expectRefusal();
    expect(field('#amount-0').value).toBe('5800');

    const second = page.refresh();
    TestBed.tick();
    lease.charges[0].receivedAmount = 2000;
    lease.charges[0].outstandingAmount = 3800;
    read().flush(lease);
    expect(await second).toBe(true);
    await stable();
    expect(field('#amount-0').value).toBe('5800');
    expect(field('#amount-0').closest('nz-form-control')!.textContent).toContain('最多可收 $3,800');
    http.expectNone((req) => req.method === 'POST');
  });

  it('keeps the refusal and retries only the failed refresh', async () => {
    await open();
    await enter('#amount-0', '5000');
    confirm().click();
    refuse(post());
    await stable();
    fail(read());
    expect(await refreshed()).toBe(false);
    await stable();
    expectRefusal();
    expect(panel().textContent).toContain('畫面更新失敗。');
    expect(panel().textContent).not.toContain('已收款');
    expect(confirm()).toBeNull();
    expect(field('#amount-0').disabled).toBe(true);
    button('重新讀取').click();
    lease.charges[0].receivedAmount = 2000;
    lease.charges[0].outstandingAmount = 3800;
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expectRefusal();
    expect(panel().textContent).not.toContain('畫面更新失敗。');
    expect(field('#amount-0').value).toBe('5000');
    expect(panel().textContent).toContain('最多可收 $3,800');
    expect(confirm().disabled).toBe(false);
    http.expectNone((req) => req.method === 'POST');
  });

  it('keeps edits on refusal and validates them against the updated balance', async () => {
    await open();
    await enter('#amount-0', '5000');
    confirm().click();
    refuse(post());
    await stable();
    lease.charges[0].receivedAmount = 2000;
    lease.charges[0].outstandingAmount = 3800;
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expectRefusal();
    expect(field('#amount-0').value).toBe('5000');
    expect(panel().textContent).toContain('最多可收 $3,800');
  });

  it('keeps the body and key locked through an in-progress resend until success', async () => {
    const first = await unknown();
    const key = first.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    for (const pending of [true, false]) {
      button('重新送出').click();
      const retry = post();
      expect(retry.request.body).toEqual(first.body);
      expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
      if (pending) {
        fail(retry, 409, 'platform.idempotency_in_progress');
        await stable();
        expect(panel().textContent).toContain('無法確認是否已儲存');
        expect(field('input:enabled')).toBeNull();
      } else {
        accept(retry);
        read().flush(lease);
        expect(await refreshed()).toBe(true);
        await stable();
        expect(panel().textContent).toContain('已收 A05 陳小華 $14,600');
      }
    }
  });

  it('only resets the unknown draft after successful verification', async () => {
    await unknown();
    button('重新讀取確認').click();
    fail(read());
    expect(await refreshed()).toBe(false);
    await stable();
    expect(field('#amount-0').value).toBe('3000');
    expect(field('#amount-0').disabled).toBe(true);
    button('重新讀取確認').click();
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(field('#amount-0').value).toBe('5800');
    expect(field('#amount-0').disabled).toBe(false);
    expect(panel().querySelector('nz-alert')).toBeNull();
  });

  it('stores only the generic destination on expired login', async () => {
    const remember = vi.spyOn(TestBed.inject(CreateReminder), 'remember');
    await unknown();
    button('重新送出').click();
    fail(post(), 401);
    await stable();
    expect(remember).toHaveBeenCalledWith(
      { name: '新增收款', listName: '物業工作台', list: '/workbench' },
      expect.any(String),
    );
  });
  const settlement = () =>
    panel().querySelectorAll<HTMLInputElement>('app-collection-amount input[type=checkbox]');
  it.each([
    [1, '已收 A05 陳小華 $16,600，差額 $800 已結清'],
    [2, '已收 A05 陳小華 $15,300，差額 $2,100 已結清'],
  ] as const)(
    'settles only the %i checked shortfalls and reports the total',
    async (count, message) => {
      const toast = vi.spyOn(TestBed.inject(NzMessageService), 'success');
      await open();
      await enter('#amount-0', '5000');
      settlement()[0].click();
      if (count === 2) {
        await enter('#amount-1', '4500');
        settlement()[1].click();
      }
      confirm().click();
      const req = post();
      expect(req.request.body.items).toEqual([
        { chargeId: lease.charges[0].id, amount: 5000, settle: true },
        count === 2
          ? { chargeId: lease.charges[1].id, amount: 4500, settle: true }
          : { chargeId: lease.charges[1].id, amount: 5800 },
        { chargeId: lease.charges[2].id, amount: 5800 },
      ]);
      accept(req);
      expect(toast).toHaveBeenCalledWith(message);
      paid(3);
      read().flush(lease);
      await stable();
      expect(panel().querySelector('nz-alert')!.textContent.trim()).toBe(message);
    },
  );

  const dialog = () => document.querySelector('[role=dialog]')!;
  const choose = (label: string) =>
    [...dialog().querySelectorAll('button')].find((b) => b.textContent.trim() === label)!.click();
  async function duplicate(readFails = false, update?: () => void) {
    await open();
    await enter('#amount-0', '5000');
    settlement()[0].click();
    confirm().click();
    const first = post();
    expect(first.request.body.confirmDuplicate).toBeUndefined();
    fail(first, 409, 'leasing.receipt_possible_duplicate');
    await stable();
    expect(dialog()).toBeNull();
    update?.();
    if (readFails) fail(read());
    else read().flush(lease);
    await stable();
    await vi.waitFor(() => expect(document.querySelectorAll('[role=dialog]')).toHaveLength(1));
    expect(dialog().textContent).toContain('可能重複收款，仍要記錄嗎？');
    return first.request;
  }

  it('lists only matching active receipts from the reread once and keeps the draft on cancel', async () => {
    const receipt = {
      chargeId: lease.charges[3].id,
      kind: lease.charges[3].kind,
      cycle: lease.charges[3].cycle,
      startDate: lease.charges[3].startDate,
      endDate: lease.charges[3].endDate,
      receivedDate: '2026-03-10',
      amount: 5000,
      method: 'transfer' as const,
      recordedAt: '2026-03-10T01:00:00Z',
      isSettlement: false,
      allowedActions: [],
    };
    await duplicate(false, () => {
      lease.receipts = [
        { ...receipt, id: '1', handlerName: '林雅琪' },
        { ...receipt, id: '2', handlerName: '陳瑋', amount: 5800 },
        { ...receipt, id: '3', handlerName: '作廢者', voidedAt: receipt.recordedAt },
        { ...receipt, id: '4', handlerName: '不同日期', receivedDate: '2026-03-09' },
        { ...receipt, id: '5', handlerName: '不同方式', method: 'cash' },
        { ...receipt, id: '6', handlerName: '不同金額', amount: 4000 },
      ];
    });
    const text = dialog().textContent;
    const charge = lease.charges[3];
    expect(text).toContain(
      `已有 2026-03-10 月繳租金 ${charge.startDate} 至 ${charge.endDate} 匯款 $5,000（林雅琪 登記）。`,
    );
    expect(text.split('匯款 $5,800（陳瑋 登記）')).toHaveLength(2);
    expect(text).not.toMatch(/作廢者|不同日期|不同方式|不同金額/);
    choose('取消');
    await stable();
    expect(field('#amount-0').value).toBe('5000');
    expect(settlement()[0].checked).toBe(true);
    expect(panel().textContent).not.toContain('畫面更新失敗。');
    expect(confirm().disabled).toBe(false);
    http.expectNone((r) => r.method === 'POST');
  });

  it('locks the draft on cancel after a failed reread until refresh succeeds', async () => {
    await duplicate(true);
    choose('取消');
    await vi.waitFor(() => expect(dialog()).toBeNull());
    await stable();
    expect(panel().textContent).toContain('畫面更新失敗。');
    expect(field('#amount-0').value).toBe('5000');
    expect(settlement()[0].checked).toBe(true);
    expect(field('#amount-0').disabled).toBe(true);
    expect(confirm()).toBeNull();
    http.expectNone((r) => r.method === 'POST');
    button('重新讀取').click();
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(panel().textContent).not.toContain('畫面更新失敗。');
    expect(field('#amount-0').value).toBe('5000');
    expect(settlement()[0].checked).toBe(true);
    expect(confirm().disabled).toBe(false);
  });

  it('allows confirmation after a failed read with a new key and shows a normal refusal', async () => {
    const first = await duplicate(true);
    expect(dialog().textContent).toContain('已有相同日期、金額與方式的收款。');
    choose('仍要記錄');
    const second = post();
    expect(second.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(second.request.headers.get('Idempotency-Key')).not.toBe(
      first.headers.get('Idempotency-Key'),
    );
    expect(second.request.body).toEqual({ ...first.body, confirmDuplicate: true });
    refuse(second);
    await stable();
    read().flush(lease);
    await stable();
    await vi.waitFor(() => expect(dialog()).toBeNull());
    expectRefusal();
  });

  it('rechecks the refreshed balance before confirming', async () => {
    await duplicate(false, () => {
      lease.charges[0].receivedAmount = 2000;
      lease.charges[0].outstandingAmount = 3800;
    });
    const focus = vi.spyOn(field('#amount-0'), 'focus');
    choose('仍要記錄');
    await stable();
    expect(focus).toHaveBeenCalled();
    await vi.waitFor(() => expect(dialog()).toBeNull());
    expect(panel().textContent).toContain('最多可收 $3,800');
    http.expectNone((r) => r.method === 'POST');
  });

  it('resends a confirmed unknown outcome with the same confirmation and key', async () => {
    await duplicate();
    choose('仍要記錄');
    const second = post();
    expect(second.request.body.confirmDuplicate).toBe(true);
    fail(second);
    await stable();
    expect(panel().textContent).toContain('無法確認是否已儲存');
    button('重新送出').click();
    const retry = post();
    expect(retry.request.body).toEqual(second.request.body);
    expect(retry.request.headers.get('Idempotency-Key')).toBe(
      second.request.headers.get('Idempotency-Key'),
    );
    accept(retry);
    read().flush(lease);
    await stable();
    await vi.waitFor(() => expect(dialog()).toBeNull());
    expect(panel().textContent).toContain('差額 $800 已結清');
  });

  it.each(['confirmation', 'resend'])(
    'does not reopen the dialog on a duplicate refusal after %s',
    async (step) => {
      await duplicate();
      choose('仍要記錄');
      let request = post();
      await vi.waitFor(() => expect(dialog()).toBeNull());
      if (step === 'resend') {
        fail(request);
        await stable();
        button('重新送出').click();
        request = post();
      }
      const title = '已有相同日期、金額與方式的收款，請確認是否重複';
      request.flush(
        {
          type: 'about:blank',
          status: 409,
          title,
          code: 'leasing.receipt_possible_duplicate',
          operationRefused: true,
        },
        {
          status: 409,
          statusText: 'Conflict',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await stable();
      read().flush(lease);
      expect(await refreshed()).toBe(true);
      await stable();
      expect(dialog()).toBeNull();
      expect(panel().textContent).toContain(title);
    },
  );

  describe('void receipt', () => {
    const action = () => root().querySelector<HTMLButtonElement>('app-receipt-history button')!;
    const dialog = () => document.querySelector('app-void-receipt-dialog')!;
    const reason = () => dialog().querySelector('input')!;
    const save = () =>
      document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
    const request = () => http.expectOne({ method: 'POST', url: path() + '/receipts/r1/void' });

    async function history(isSettlement = false) {
      const receipt = {
        id: 'r1',
        chargeId: lease.charges[2].id,
        kind: lease.charges[2].kind,
        cycle: lease.charges[2].cycle,
        startDate: lease.charges[2].startDate,
        endDate: lease.charges[2].endDate,
        amount: 2900,
        method: 'cash' as const,
        receivedDate: '2026-03-10',
        recordedAt: '2026-03-10T03:00:00Z',
        handlerName: '林雅琪',
        isSettlement,
        allowedActions: ['leasing.receipt.void'],
      };
      lease.receipts = [{ ...receipt, id: 'r2', allowedActions: [] }, receipt];
      await open();
      root().querySelectorAll<HTMLElement>('[role=tab]')[1].click();
      await stable();
    }

    async function start(value = '金額誤植') {
      action().click();
      await stable();
      reason().value = value;
      reason().dispatchEvent(new Event('input'));
      save().click();
      const req = request();
      expect(req.request.body).toEqual({ reason: value });
      return req;
    }

    it('offers void only on authorized rows and describes the charge settlement', async () => {
      lease.charges[2].status = 'settled';
      await history();
      const rows = root().querySelectorAll('app-receipt-history tbody tr');
      expect(rows[0].querySelector('button')).toBeNull();
      expect(rows[1].querySelector('button')?.textContent.trim()).toBe('作廢');
      action().click();
      await stable();
      expect(document.querySelector('.ant-modal-title')?.textContent).toContain('$2,900');
      expect(dialog().textContent).toContain('結清也會一併取消。');
      expect(dialog().textContent).toContain('最多 200 字');
      expect(dialog().querySelector('.ant-form-item-required')).toBeTruthy();
      expect(save().textContent.trim()).toBe('作廢');
      expect(save().classList.contains('ant-btn-dangerous')).toBe(true);
    });

    it('omits the settlement warning for an unsettled charge even on a settlement receipt', async () => {
      await history(true);
      action().click();
      await stable();
      expect(dialog().textContent).not.toContain('結清也會一併取消。');
    });

    it('refreshes after void and keeps edited amounts', async () => {
      const toast = vi.spyOn(TestBed.inject(NzMessageService), 'success');
      await history();
      await enter('#amount-0', '3000');
      (await start()).flush({});
      await vi.waitFor(() => expect(dialog()).toBeNull());
      await stable();
      lease.receipts[1].allowedActions = [];
      read().flush(lease);
      expect(await refreshed()).toBe(true);
      await stable();
      expect(action()).toBeNull();
      expect(field('#amount-0').value).toBe('3000');
      expect(toast).toHaveBeenCalledWith('已作廢');
    });

    it.each([
      ['blank', '   ', 'leasing.void_reason_required', '請填寫作廢原因'],
      ['201 characters', '字'.repeat(201), 'leasing.void_reason_too_long', '原因過長'],
    ])('keeps the backend field error and input for %s', async (_, value, code, message) => {
      await history();
      const req = await start(value);
      req.flush(
        {
          type: 'about:blank',
          status: 422,
          title: message,
          code,
          errors: [{ field: 'reason', code, message }],
        },
        {
          status: 422,
          statusText: 'Invalid',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await stable();
      expect(dialog().querySelector('app-field-errors')?.textContent).toContain(message);
      expect(reason().value).toBe(value);
      expect(reason().disabled).toBe(false);
    });

    it('shows an already voided refusal and refreshes', async () => {
      await history();
      (await start()).flush(
        {
          type: 'about:blank',
          title: '此筆收款已作廢',
          status: 409,
          code: 'leasing.receipt_already_voided',
          operationRefused: true,
        },
        {
          status: 409,
          statusText: 'Conflict',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await stable();
      read().flush(lease);
      expect(await refreshed()).toBe(true);
      await stable();
      expect(dialog()).not.toBeNull();
      expect(dialog().querySelector('nz-alert')?.textContent).toContain('此筆收款已作廢');
      expect(dialog().textContent).not.toContain('無法確認是否已作廢');
      expect(reason().disabled).toBe(false);
    });

    it.each([false, true])(
      'reuses the locked reason and key with in-progress retry %s',
      async (pending) => {
        await history();
        const first = await start();
        const key = first.request.headers.get('Idempotency-Key');
        expect(key).toBeTruthy();
        fail(first);
        await stable();
        if (pending) {
          save().click();
          const retry = request();
          expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
          fail(retry, 409, 'platform.idempotency_in_progress');
          await stable();
        }
        expect(reason().disabled).toBe(true);
        expect(dialog().textContent).toContain('無法確認是否已作廢');
        save().click();
        const retry = request();
        expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
        expect(retry.request.body).toEqual(first.request.body);
        retry.flush({});
        await vi.waitFor(() => expect(dialog()).toBeNull());
        await stable();
        read().flush(lease);
        expect(await refreshed()).toBe(true);
      },
    );

    it('disables void while collection is pending or unknown', async () => {
      await history();
      await enter('#amount-0', '3000');
      confirm().click();
      await stable();
      expect(action().disabled).toBe(true);
      fail(post());
      await stable();
      expect(action().disabled).toBe(true);
      button('重新送出').click();
      accept(post());
      read().flush(lease);
      expect(await refreshed()).toBe(true);
      await stable();
      expect(action().disabled).toBe(false);
    });

    it('warns when refresh after void fails', async () => {
      const toast = vi.spyOn(TestBed.inject(NzMessageService), 'warning');
      await history();
      (await start()).flush({});
      await vi.waitFor(() => expect(dialog()).toBeNull());
      await stable();
      fail(read());
      expect(await refreshed()).toBe(false);
      expect(toast).toHaveBeenCalledWith('已作廢，但畫面更新失敗，請重新整理');
    });
  });
});
