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
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of } from 'rxjs';
import { collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails } from '../../../api/generated/client/model';
import { CreateReminder } from '../../../core/create-reminder';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('LEASE-042 workbench charge adjustment', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let http: HttpTestingController;
  let lease: LeaseDetails;

  let refreshed: () => Promise<boolean>;
  const stable = () => harness.fixture.whenStable();
  const root = () => harness.routeNativeElement!;
  const panel = () => root().querySelector('app-collection-panel')!;
  const field = (selector: string) => panel().querySelector<HTMLInputElement>(selector)!;
  const confirm = () => field('button[type=submit]');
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
      if (req.params.get('view') === 'due') {
        const row = json.items.find((item) => item.room.id === lease.room.id)!;
        const rentOutstanding = lease.charges
          .slice(0, 3)
          .reduce((sum, c) => sum + c.outstandingAmount, 0);
        const due = {
          rentOutstanding,
          depositOutstanding: 0,
          earliestDueDate: '2026-01-01',
          overdueDays: 59,
        };
        return reply({ ...json, items: [{ ...row, due }], total: 1 });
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
    lease.charges[0].allowedActions.push('leasing.charge.adjust');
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
  });

  afterEach(() => {
    vi.useRealTimers();
    http.verify();
  });

  const schedule = () => root().querySelector('app-lease-data app-panel-table')!;
  const action = () => schedule().querySelector<HTMLButtonElement>('button')!;
  const dialog = () => document.querySelector('app-adjust-charge-dialog')!;
  const amount = () => dialog().querySelector('input')!;
  const save = () =>
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
  const request = () =>
    http.expectOne({ method: 'POST', url: path() + '/charges/' + lease.charges[0].id + '/adjust' });

  async function open() {
    page.selectRoom(page.left().items.find((item) => item.text.startsWith('A05'))!.id);
    await stable();
    read().flush(structuredClone(lease));
    await stable();
    root().querySelector<HTMLButtonElement>('app-lease-data button[aria-expanded]')!.click();
    await stable();
  }

  function enter(input: HTMLInputElement, value: string) {
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  async function edit(value = '5500') {
    action().click();
    await stable();
    enter(amount(), value);
    save().click();
    await stable();
  }

  function fail(
    req: TestRequest,
    status = 500,
    code = 'internal',
    title = '暫時無法處理',
    field?: string,
  ) {
    req.flush(
      {
        type: 'about:blank',
        status,
        code,
        title,
        ...(field ? { errors: [{ code, field, message: title }] } : {}),
      },
      { status, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
    );
  }

  async function success(req: TestRequest, value = 5500) {
    expect(req.request.body).toEqual({ amount: value });
    Object.assign(lease.charges[0], {
      amountDue: value,
      outstandingAmount: value,
      status: value ? 'overdue' : 'waived',
    });
    req.flush({ amountDue: value });
    await vi.waitFor(() => expect(dialog()).toBeNull());
    await stable();
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
  }

  it('offers adjustment only for allowed rows and prefills the current amount', async () => {
    await open();
    expect(schedule().querySelector('th:last-child')?.textContent.trim()).toBe('操作');
    expect(schedule().querySelectorAll('button')).toHaveLength(1);
    expect(
      schedule().querySelector('tbody tr:nth-child(2) td:last-child')?.textContent.trim(),
    ).toBe('');
    action().click();
    await stable();
    expect(dialog().querySelector('app-dialog-form')).toBeTruthy();
    expect(amount().value).toBe('5800');
    expect(dialog().textContent).toContain('目前應繳 $5,800');
  });

  it('refreshes the schedule and preserves edited collection amounts', async () => {
    const toast = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    await open();
    enter(field('#amount-0'), '3000');
    await edit();
    await success(request());
    expect(schedule().querySelector('tbody td:nth-child(3)')?.textContent).toContain('$5,500');
    expect(field('#amount-0').value).toBe('3000');
    expect(toast).toHaveBeenCalledWith('已調整應繳金額為 $5,500');
  });

  it('removes waived rent from collection and the due total', async () => {
    await open();
    const list = () => root().querySelector('app-selectable-list')!.textContent;
    expect(list()).toContain('$17,400');
    expect(panel().textContent).toContain(lease.charges[0].dueDate);
    await edit('0');
    await success(request(), 0);
    expect(schedule().querySelector('tbody tr')?.textContent).toContain('免收');
    expect(panel().textContent).not.toContain(lease.charges[0].dueDate);
    expect(list()).toContain('$11,600');
  });

  it.each(['５，５００', '5,500'])('submits %s as an integer', async (value) => {
    await open();
    await edit(value);
    await success(request());
  });

  it.each([
    ['   ', '請填寫應繳金額'],
    ['-1', '應繳金額不可小於 0'],
    ['1.5', '應繳金額格式不正確'],
    ['１．０', '應繳金額格式不正確'],
    ['1,23', '應繳金額格式不正確'],
    ['abc', '應繳金額格式不正確'],
    ['2147483648', '應繳金額不可大於 2147483647'],
  ])('blocks "%s" before sending', async (value, message) => {
    await open();
    await edit(value);
    expect(dialog().querySelector('app-field-errors')?.textContent).toContain(message);
    expect(amount().disabled).toBe(false);
    http.expectNone((req) => req.method === 'POST');
  });

  it('shows unchanged amount under the field after backend refusal', async () => {
    await open();
    await edit('5800');
    const req = request();
    expect(req.request.body).toEqual({ amount: 5800 });
    fail(req, 422, 'leasing.charge_amount_unchanged', '應繳金額沒有變更', 'amount');
    await stable();
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(dialog().querySelector('app-field-errors')?.textContent).toContain('應繳金額沒有變更');
    expect(amount().disabled).toBe(false);
  });

  it('refreshes the current amount by charge id without losing the field refusal or input', async () => {
    await open();
    await edit('５，５００');
    expect(dialog().textContent).toContain('目前應繳 $5,800');
    fail(request(), 422, 'leasing.charge_amount_unchanged', '應繳金額沒有變更', 'amount');
    await stable();
    const charge = lease.charges.shift()!;
    lease.charges.push({ ...charge, amountDue: 5500, outstandingAmount: 5500 });
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(dialog().textContent).toContain('目前應繳 $5,500');
    expect(amount().value).toBe('５，５００');
    expect(dialog().querySelector('app-field-errors')?.textContent).toContain('應繳金額沒有變更');
  });

  it('reports a concurrent receipt and reloads allowed actions', async () => {
    await open();
    await edit();
    fail(request(), 409, 'leasing.charge_has_receipts', '此款項已有收款，請先作廢收款紀錄');
    await stable();
    Object.assign(lease.charges[0], {
      receivedAmount: 5800,
      outstandingAmount: 0,
      status: 'paid',
      allowedActions: [],
    });
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    expect(dialog().querySelector('nz-alert')?.textContent).toContain('此款項已有收款');
    expect(action()).toBeNull();
  });

  const voidRequest = () => http.expectOne({ method: 'POST', url: path() + '/receipts/r1/void' });
  const tab = (index: number) => root().querySelectorAll<HTMLElement>('[role=tab]')[index].click();

  async function voidReceipt() {
    const charge = lease.charges[0];
    Object.assign(charge, {
      receivedAmount: 5800,
      outstandingAmount: 0,
      status: 'paid',
      allowedActions: [],
    });
    lease.receipts = [
      {
        id: 'r1',
        chargeId: charge.id,
        kind: charge.kind,
        cycle: charge.cycle,
        startDate: charge.startDate,
        endDate: charge.endDate,
        amount: 5800,
        method: 'cash',
        receivedDate: '2026-03-10',
        recordedAt: '2026-03-10T03:00:00Z',
        handlerName: '林雅琪',
        isSettlement: false,
        allowedActions: ['leasing.receipt.void'],
      },
    ];
    await open();
    expect(action()).toBeNull();
    tab(1);
    await stable();
    root().querySelector<HTMLButtonElement>('app-receipt-history button')!.click();
    await stable();
    enter(document.querySelector<HTMLInputElement>('#void-reason')!, '金額誤植');
    save().click();
    return voidRequest();
  }

  it('shows the action after a void restores permission', async () => {
    const request = await voidReceipt();
    Object.assign(lease.charges[0], {
      receivedAmount: 0,
      outstandingAmount: 5800,
      status: 'overdue',
      allowedActions: ['leasing.charge.adjust'],
    });
    Object.assign(lease.receipts[0], { voidedAt: '2026-03-10T03:10:00Z', allowedActions: [] });
    request.flush({});
    await vi.waitFor(() => expect(document.querySelector('app-void-receipt-dialog')).toBeNull());
    await stable();
    read().flush(lease);
    expect(await refreshed()).toBe(true);
    await stable();
    tab(0);
    await stable();
    root().querySelector<HTMLButtonElement>('app-lease-data button[aria-expanded]')!.click();
    await stable();
    expect(action().textContent.trim()).toBe('調整');
  });

  it('does not set a login reminder after a 401 void retry', async () => {
    const remember = vi.spyOn(TestBed.inject(CreateReminder), 'remember');
    fail(await voidReceipt());
    await stable();
    save().click();
    fail(voidRequest(), 401);
    await stable();
    expect(remember).not.toHaveBeenCalled();
  });

  async function retry() {
    await open();
    await edit();
    const first = request();
    const key = first.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    fail(first);
    await stable();
    expect(amount().disabled).toBe(true);
    expect(dialog().textContent).toContain('請再按「儲存」重送');
    save().click();
    const second = request();
    expect(second.request.body).toEqual(first.request.body);
    expect(second.request.headers.get('Idempotency-Key')).toBe(key);
    return second;
  }

  it('locks unknown input and resends with the original key', async () => {
    await success(await retry());
  });

  it('keeps an in-progress retry unknown', async () => {
    const second = await retry();
    fail(second, 409, 'platform.idempotency_in_progress');
    await stable();
    expect(amount().disabled).toBe(true);
    expect(dialog().textContent).toContain('請再按「儲存」重送');
    save().click();
    const third = request();
    expect(third.request.headers.get('Idempotency-Key')).toBe(
      second.request.headers.get('Idempotency-Key'),
    );
    await success(third);
  });

  it('does not set a login reminder after a 401 retry', async () => {
    const remember = vi.spyOn(TestBed.inject(CreateReminder), 'remember');
    fail(await retry(), 401);
    await stable();
    expect(remember).not.toHaveBeenCalled();
  });

  it('disables adjustment while collection is pending or unknown', async () => {
    await open();
    confirm().click();
    await stable();
    expect(action().disabled).toBe(true);
    fail(post());
    await stable();
    expect(action().disabled).toBe(true);
  });

  it('warns after a successful adjustment if refresh fails', async () => {
    const warning = vi.spyOn(TestBed.inject(NzMessageService), 'warning');
    await open();
    await edit();
    request().flush({ amountDue: 5500 });
    await vi.waitFor(() => expect(dialog()).toBeNull());
    await stable();
    fail(read());
    expect(await refreshed()).toBe(false);
    expect(warning).toHaveBeenCalledWith('已調整，但畫面更新失敗，請重新整理');
  });
});
