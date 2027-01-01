import { provideLocationMocks } from '@angular/common/testing';
import {
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';
import { of } from 'rxjs';
import { collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('collection refresh', () => {
  const rowsPath = '/api/v1/workbench-rows';
  const sample = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1')).json;
  const rows = { ...sample, items: sample.items.slice(0, 6), total: 6 };
  const due = rows.items
    .filter((row) => ['A05', 'A06'].includes(row.room.number))
    .map((row) => ({
      ...row,
      due: {
        overdueDays: 31,
        earliestDueDate: '2026-01-01',
        rentOutstanding: 17400,
        depositOutstanding: 0,
      },
    }));
  let lease: LeaseDetails;
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let http: HttpTestingController;
  let hold: boolean;
  let refreshed: () => Promise<boolean>;
  const path = () => '/api/v1/leases/' + lease.id;
  const root = () => harness.routeNativeElement!;
  const stable = () => harness.fixture.whenStable();
  const click = (selector: string) => root().querySelector<HTMLElement>(selector)!.click();
  const panel = () => root().querySelector('app-collection-panel')!;
  const banner = () => panel().querySelector('.ant-alert-success');
  const list = (filtered: boolean) =>
    http.expectOne((req) => req.url === rowsPath && req.params.has('view') === filtered);
  const read = () => http.expectOne(path());
  const error = { status: 500, statusText: 'Error' };
  const backend: HttpInterceptorFn = (req, next) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({
        allowedActions: ['leasing.room.list', 'leasing.room.view', 'leasing.lease.view'],
      });
    if (req.url === rowsPath) {
      if (hold) return next(req);
      return reply(req.params.has('view') ? { ...rows, items: due, total: due.length } : rows);
    }
    if (req.url.startsWith(path())) return next(req);
    const replies: Record<string, unknown> = tabReplies;
    return reply((replies['GET ' + req.url] as { json: unknown }).json);
  };

  async function pick(number: string) {
    page.selectRoom(page.left().items.find((item) => item.text.startsWith(number))!.id);
    await stable();
  }

  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-03-10T04:00:00Z'));
    hold = false;
    lease = collectionLease();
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
    page = await harness.navigateByUrl('/workbench?view=due', PropertyWorkbenchPage);
    const refresh = vi.spyOn(page, 'refresh');
    refreshed = () => refresh.mock.results.at(-1)!.value;
    await stable();
    await pick('A05');
    read().flush(structuredClone(lease));
    await stable();
  });
  afterEach(() => {
    vi.useRealTimers();
    http.verify();
  });

  function submit() {
    click('app-collection-panel button[type=submit]');
    return http.expectOne(path() + '/receipts');
  }

  async function collect() {
    submit().flush({ receipts: [{ id: 'r1', amount: 17400 }], allowedActions: [] });
    lease.receipts = [
      {
        id: 'r1',
        chargeId: lease.charges[0].id,
        kind: lease.charges[0].kind,
        cycle: lease.charges[0].cycle,
        startDate: lease.charges[0].startDate,
        endDate: lease.charges[0].endDate,
        amount: 5800,
        method: 'cash',
        receivedDate: '2026-03-10',
        recordedAt: '2026-03-10T03:00:00Z',
        handlerName: '林雅琪',
        isSettlement: false,
        allowedActions: ['leasing.receipt.void'],
      },
    ];
    lease.charges[3].allowedActions.push('leasing.charge.adjust');
    read().flush(lease);
    await stable();
    expectBanner();
  }

  function expectBanner() {
    expect(banner()?.textContent).toContain('已收 A05');
    expect(banner()?.querySelector('button')?.textContent).toContain('下一筆');
  }

  async function edit(action: 'void' | 'adjust') {
    if (action === 'void') {
      root().querySelectorAll<HTMLElement>('[role=tab]')[1].click();
      await stable();
      click('app-receipt-history button');
    } else {
      click('app-lease-data button[aria-expanded]');
      await stable();
      click('app-lease-data app-panel-table button');
    }
    await stable();
    const input = document.querySelector<HTMLInputElement>('.ant-modal-body input')!;
    input.value = action === 'void' ? '金額誤植' : '5500';
    input.dispatchEvent(new Event('input'));
    await stable();
  }

  function save(action: 'void' | 'adjust') {
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    return http.expectOne(
      path() +
        (action === 'void' ? '/receipts/r1/void' : '/charges/' + lease.charges[3].id + '/adjust'),
    );
  }

  async function saved(action: 'void' | 'adjust') {
    await edit(action);
    save(action).flush(action === 'void' ? {} : { amountDue: 5500 });
    await vi.waitFor(() => expect(document.querySelector('.ant-modal-body')).toBeNull());
    await stable();
  }

  it.each(['void', 'adjust'] as const)(
    'clears the payment and next action on %s before reloading',
    async (action) => {
      await collect();
      await saved(action);
      expect(banner()).toBeNull();
      expect(panel().textContent).not.toContain('下一筆');
      read().flush(lease);
      await stable();
      expect(banner()).toBeNull();
    },
  );

  it('keeps the payment and next action on cancel', async () => {
    await collect();
    await edit('void');
    document
      .querySelector<HTMLButtonElement>('.ant-modal-footer button:not(.ant-btn-primary)')!
      .click();
    await vi.waitFor(() => expect(document.querySelector('.ant-modal-body')).toBeNull());
    expectBanner();
  });

  it('keeps the payment and next action after refusal and reread', async () => {
    await collect();
    await edit('void');
    save('void').flush(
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
    await stable();
    expectBanner();
  });

  it('keeps the payment hidden if the adjustment refresh fails', async () => {
    await collect();
    await saved('adjust');
    read().flush({}, error);
    await stable();
    expect(banner()).toBeNull();
    expect(panel().textContent).not.toContain('下一筆');
  });

  it('blocks tenant selection during outcome verification', async () => {
    submit().flush({}, error);
    await stable();
    [...panel().querySelectorAll('button')]
      .find((b) => b.textContent.trim() === '重新讀取確認')!
      .click();
    const pending = read();
    await pick('A06');
    expect(page.selected()?.lease?.id).toBe(lease.id);
    expect(pending.cancelled).toBe(false);
    pending.flush(lease);
    await stable();
  });

  it.each(['collect', 'void', 'adjust'] as const)(
    'applies both lists without replacing the new tenant after %s',
    async (action) => {
      const warning = vi.spyOn(TestBed.inject(NzMessageService), 'warning');
      if (action !== 'collect') await collect();
      hold = true;
      if (action === 'collect')
        submit().flush({ receipts: [{ id: 'r1', amount: 17400 }], allowedActions: [] });
      else await saved(action);
      const old = read();
      if (action === 'adjust')
        old.flush({ ...lease, tenant: { ...lease.tenant, phones: ['old'] } });
      await pick('A06');
      if (action !== 'adjust') expect(old.cancelled).toBe(true);
      const before = panel().textContent;
      const remaining = due.filter((row) => row.room.number === 'A06');
      list(false).flush({ ...rows, items: remaining, total: 1 });
      list(true).flush({ ...rows, items: remaining, total: 1 });
      expect(await refreshed()).toBe(true);
      await stable();
      expect(page.scopeRooms.list.value()).toEqual(remaining);
      expect(page.left().items.map((item) => item.text)).toEqual(['A06 何文清']);
      expect(page.selected()?.room.number).toBe('A06');
      expect(panel().textContent).toBe(before);
      expect(root().textContent).not.toContain('old');
      expect(root().textContent).not.toContain('畫面更新失敗');
      expect(warning).not.toHaveBeenCalled();
    },
  );

  it('retains both lists without showing the failure on the next tenant', async () => {
    const before = page.left().items;
    hold = true;
    submit().flush({ receipts: [{ id: 'r1', amount: 17400 }], allowedActions: [] });
    const old = read();
    await pick('A06');
    expect(old.cancelled).toBe(true);
    list(false).flush({ ...rows, items: [], total: 0 });
    list(true).flush({}, error);
    expect(await refreshed()).toBe(false);
    await stable();
    expect(page.scopeRooms.list.value()).toEqual(rows.items);
    expect(page.left().items).toEqual(before);
    expect(page.selected()?.room.number).toBe('A06');
    expect(panel().textContent).not.toContain('畫面更新失敗');
  });
});
