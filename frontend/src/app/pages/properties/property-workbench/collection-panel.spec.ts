import {
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { By } from '@angular/platform-browser';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { delay, of } from 'rxjs';
import { addDeposit, collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails, Room } from '../../../api/generated/client/model';
import { workbenchRoutes } from '../workbench.routes';
import { CollectionPanel } from './collection-panel';
import { CollectionFields } from './collection-fields';
import { RoomPanel } from './room-panel';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench collection panel', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let lease: LeaseDetails;
  let reads: string[];
  let listReads: number;
  let holdLease: boolean;
  const stable = () => harness.fixture.whenStable();
  const panel = () =>
    harness.routeNativeElement!.querySelector<HTMLElement>('app-grid-item:last-child > app-panel')!;
  const field = (selector: string) => panel().querySelector<HTMLInputElement>(selector)!;
  const nextButton = () =>
    Array.from(panel().querySelectorAll('button')).find(
      (button) => button.textContent.trim() === '顯示下一期',
    )!;
  const rows = () => Array.from(panel().querySelectorAll('tbody tr'));
  const method = () =>
    panel()
      .querySelector('nz-radio-group input:checked')
      ?.parentElement?.parentElement?.textContent?.trim();
  const replies: Record<string, unknown> = tabReplies;
  const backend: HttpInterceptorFn = (req, next) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({
        allowedActions: [
          'leasing.room.list',
          'leasing.room.view',
          'leasing.lease.view',
          'leasing.lease.create',
        ],
      });
    if (req.url === '/api/v1/workbench-rows') {
      if (req.params.get('view') === 'expiring') listReads++;
      return reply(
        tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams(req.params.toString())).json,
      ).pipe(delay(0));
    }
    const { json } = replies[req.method + ' ' + req.url] as { json: unknown };
    if (req.url.startsWith('/api/v1/leases/')) {
      reads.push(req.url);
      if (holdLease) return next(req);
      return reply({ ...(json as LeaseDetails), charges: lease.charges });
    }
    return reply(json);
  };

  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-03-10T04:00:00Z'));
    holdLease = false;
    reads = [];
    listReads = 0;
    lease = collectionLease();
    TestBed.configureTestingModule({
      providers: [
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
        provideHttpClientTesting(),
      ],
    });
    harness = await RouterTestingHarness.create();
    page = await harness.navigateByUrl('/workbench', PropertyWorkbenchPage);
    await stable();
  });
  afterEach(() => vi.useRealTimers());

  async function select(number: string) {
    page.selectRoom(page.left().items.find((item) => item.text.startsWith(number))!.id);
    await stable();
  }

  async function enter(selector: string, value: string) {
    const input = field(selector);
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await stable();
  }

  it.each([
    [0, '載入中'],
    [500, '無法讀取租約'],
    [403, '您沒有檢視此頁的權限'],
    [404, '找不到此租約'],
  ] as const)(
    'keeps lease state %i in the upper panel across tab changes',
    async (status, message) => {
      holdLease = true;
      await select('A05');
      const request = TestBed.inject(HttpTestingController).expectOne({
        method: 'GET',
        url: '/api/v1/leases/' + lease.id,
      });
      if (status) {
        request.flush(
          {
            type: 'about:blank',
            title: status === 403 ? '沒有權限' : message,
            status,
            code: 'internal',
          },
          { status, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
        );
        await stable();
      }
      expect(panel().textContent).toContain(message);
      const lower = panel().nextElementSibling!;
      Array.from(lower.querySelectorAll<HTMLElement>('[role=tab]'))
        .find((tab) => tab.textContent.trim() === '房間資料')!
        .click();
      await stable();
      expect(lower.textContent).toContain('冷氣、冰箱');
      expect(panel().textContent).toContain(message);
    },
  );

  it('shares one lease request and orders deposit and rent before setting defaults', async () => {
    lease.charges[0].receivedAmount = 5000;
    lease.charges[0].outstandingAmount = 800;
    lease.charges[1].amountDue = lease.charges[1].outstandingAmount = 5500;
    addDeposit(lease);
    [lease.charges[1], lease.charges[0]] = [lease.charges[0], lease.charges[1]];
    await select('A05');
    expect(reads).toEqual(['/api/v1/leases/' + lease.id]);
    const text = panel().textContent;
    for (const label of [
      '和安大樓 A05 陳小華',
      '0912-345-678',
      '租約至 2027-01-09',
      '租約操作',
      '已收 $5,000',
      '原為 $5,800',
    ])
      expect(text).toContain(label);
    expect(Array.from(panel().querySelectorAll('th'), (th) => th.textContent.trim())).toEqual([
      '收款項目',
      '應繳日',
      '未收金額',
      '本次收款',
    ]);
    expect(
      rows().map((row) => [
        row.querySelector('label')!.textContent.trim(),
        row.querySelector('input')!.checked,
        row.querySelector('nz-tag')!.textContent.trim(),
        row.querySelector<HTMLInputElement>('input[inputmode]')!.value,
      ]),
    ).toEqual([
      ['押金', true, '逾期 59 天', '11600'],
      ['月繳租金', true, '逾期 59 天', '800'],
      ['月繳租金', true, '逾期 28 天', '5500'],
      ['月繳租金', true, '今日到期', '5800'],
      ['月繳租金', false, '未到期', '5800'],
    ]);
    expect(rows()[1].textContent).toContain('2026-01-10 至 2026-02-09');
    expect(rows()[1].textContent).toContain('$800');
    expect(method()).toBe('匯款');
    expect(field('#received').value).toBe('2026-03-10');
    const next = nextButton();
    expect(next.textContent.trim()).toBe('顯示下一期');
    next.click();
    await stable();
    expect(rows()).toHaveLength(6);
    expect(rows()[5].textContent).toContain('2026-05-10');
  });

  it('distinguishes advance collection, no outstanding charges and vacancy', async () => {
    lease.charges = lease.charges.slice(3);
    await select('A05');
    expect(panel().textContent).toContain('目前沒有未收款項。如需提前收款，請勾選期別。');
    expect(rows()).toHaveLength(1);
    expect(field('#select-charge').checked).toBe(false);
    lease.charges = lease.charges.map((c) => ({
      ...c,
      status: 'settled',
      receivedAmount: 5000,
      outstandingAmount: 0,
    }));
    await select('A06');
    expect(panel().textContent).toContain('此租約沒有未收款項');
    expect(rows()).toHaveLength(0);
    await select('A10');
    expect(panel().textContent).toContain('此房間目前沒有租約');
    expect(reads).toHaveLength(2);
  });

  it('retains the amount but clears settlement when unticked', async () => {
    await select('A05');
    await enter('#amount-0', '5000');
    const settle = 'app-collection-amount input[type=checkbox]';
    expect(panel().textContent).toContain('尚差 $800');
    field(settle).click();
    await stable();
    expect(field(settle).checked).toBe(true);
    field('#select-charge').click();
    await stable();
    expect(panel().textContent).not.toContain('以此金額結清');
    field('#select-charge').click();
    await stable();
    expect(field('#amount-0').value).toBe('5000');
    expect(field(settle).checked).toBe(false);
  });

  it('displays amount and date errors under their fields on blur', async () => {
    await select('A05');
    for (const [selector, value, error] of [
      ['#amount-0', '6000', '最多可收 $5,800，超出的 $200 請另記於下一期'],
      ['#received', '2026-03-11', '收款日期不可晚於今天'],
    ]) {
      await enter(selector, value);
      const container = field(selector).closest('nz-form-control')!;
      expect(container.textContent).not.toContain(error);
      field(selector).dispatchEvent(new Event('blur'));
      await stable();
      expect(container.textContent).toContain(error);
    }
  });

  it('shows the required date error after leaving a cleared payment date', async () => {
    await select('A05');
    await enter('#received', '');
    const date = field('#received');
    const control = date.closest('nz-form-control')!;
    expect(control.textContent).not.toContain('請填寫收款日期');
    date.dispatchEvent(new Event('blur'));
    await stable();
    expect(control.textContent).toContain('請填寫收款日期');
  });

  it('shows only the deposit limit when the amount exceeds the balance', async () => {
    addDeposit(lease);
    await select('A05');
    expect(rows()[0].textContent).toContain('押金');
    await enter('#amount-0', String(lease.deposit.amount + 1));
    const amount = field('#amount-0');
    amount.dispatchEvent(new Event('blur'));
    await stable();
    expect(amount.closest('nz-form-control')!.textContent.trim()).toBe('最多可收 $11,600');
  });

  async function changeDraft() {
    await enter('#amount-0', '3000');
    field('#select-charge').click();
    field('[nz-radio-button][nzValue="現金"]').click();
    await enter('#received', '2026-03-01');
    expect(draft()).toEqual(['3000', false, '現金', '2026-03-01']);
  }
  function draft() {
    return [
      field('#amount-0').value,
      field('#select-charge').checked,
      method(),
      field('#received').value,
    ];
  }

  it('resets the draft after changing the search text for the same tenant', async () => {
    await select('A05');
    await changeDraft();
    page.selectSearch('陳小華');
    await stable();
    expect(panel().textContent).toContain('A05 陳小華');
    expect(draft()).toEqual(['5800', true, '匯款', '2026-03-10']);
  });

  it('shows the deposit and first rent unchecked before the lease starts', async () => {
    vi.setSystemTime(new Date('2026-01-09T04:00:00Z'));
    addDeposit(lease);
    await select('A05');
    expect(
      rows().map((row) => [
        row.querySelector('label')!.textContent.trim(),
        row.querySelector('input')!.checked,
      ]),
    ).toEqual([
      ['押金', false],
      ['月繳租金', false],
    ]);
    nextButton().click();
    await stable();
    expect(rows()).toHaveLength(3);
  });

  it('shows overdue rent and both charges on the nearest future date', async () => {
    lease.charges = [lease.charges[0], ...lease.charges.slice(3)];
    addDeposit(lease);
    lease.charges.at(-1)!.dueDate = lease.charges[1].dueDate;
    await select('A05');
    expect(rows().map((row) => row.querySelector('input')!.checked)).toEqual([false, true, false]);
    expect(rows()[1].textContent).toContain('2026-01-10');
    expect(panel().textContent).not.toContain('目前沒有未收款項');
  });

  it('keeps due rent visible when the deposit falls after the next rent', async () => {
    addDeposit(lease);
    lease.charges.at(-1)!.dueDate = '2026-05-10';
    await select('A05');
    expect(rows().map((row) => row.querySelector('nz-tag')!.textContent.trim())).toEqual([
      '逾期 59 天',
      '逾期 28 天',
      '今日到期',
      '未到期',
    ]);
    expect(rows()[3].textContent).toContain('2026-04-10');
    expect(panel().textContent).not.toContain('押金');
  });

  it('reveals the earlier rent before a later deposit and puts the deposit first on ties', async () => {
    lease.charges = lease.charges.slice(3);
    addDeposit(lease);
    lease.charges.at(-1)!.dueDate = lease.charges[2].dueDate;
    await select('A05');
    expect(rows()).toHaveLength(1);
    nextButton().click();
    await stable();
    expect(rows()).toHaveLength(2);
    expect(rows()[1].textContent).toContain('月繳租金');
    expect(rows()[1].textContent).toContain('2026-05-10');
    nextButton().click();
    await stable();
    expect(rows()).toHaveLength(3);
    expect(rows()[2].textContent).toContain('押金');
    expect(rows()[2].textContent).toContain('2026-06-10');
  });

  function reloadablePanel() {
    const fixture = TestBed.createComponent(CollectionPanel);
    fixture.componentRef.setInput('filter', 'all');
    const reload = () => {
      fixture.componentRef.setInput('lease', structuredClone(lease));
      fixture.detectChanges();
      return fixture.componentInstance.draft();
    };
    return { fixture, form: reload(), reload };
  }

  it('keeps edited amounts, settlement, method and date by charge id on reload', () => {
    const { form, reload } = reloadablePanel();
    form.rows[0].edit('3000');
    form.rows[0].settle = true;
    form.method = '現金';
    form.date = '2026-03-01';
    addDeposit(lease);
    lease.charges[0].receivedAmount = 500;
    lease.charges[0].outstandingAmount = 5300;
    const updated = reload();
    expect(updated.rows[1].charge.id).toBe(lease.charges[0].id);
    expect(updated.rows[1].value).toBe('3000');
    expect(updated.rows[1].settle).toBe(true);
    expect(updated.method).toBe('現金');
    expect(updated.date).toBe('2026-03-01');
  });

  it('updates unedited amounts on reload', () => {
    const { reload } = reloadablePanel();
    lease.charges[0].receivedAmount = 500;
    lease.charges[0].outstandingAmount = 5300;
    expect(reload().rows[0].value).toBe('5300');
  });

  it('follows the new balance after reverting an amount before reload', () => {
    const { form, reload } = reloadablePanel();
    form.rows[0].edit('3000');
    form.rows[0].edit('5800');
    lease.charges[0].receivedAmount = 500;
    lease.charges[0].outstandingAmount = 5300;
    expect(reload().rows[0].value).toBe('5300');
  });

  it('drops paid rows on reload', () => {
    const { reload } = reloadablePanel();
    lease.charges[0].outstandingAmount = 0;
    expect(reload().rows.map((row) => row.charge.id)).toEqual(
      lease.charges.slice(1).map((item) => item.id),
    );
  });

  it('keeps unchecked due and checked expanded charges on reload', () => {
    const { form, reload } = reloadablePanel();
    form.rows[0].checked = false;
    form.count++;
    form.rows[4].checked = true;
    const updated = reload();
    expect(updated.count).toBe(5);
    expect(updated.rows[0].checked).toBe(false);
    expect(updated.rows[4].checked).toBe(true);
  });

  it('disables all collection controls together without a submit button', async () => {
    const { form } = reloadablePanel();
    form.rows[0].edit('3000');
    const fixture = TestBed.createComponent(CollectionFields);
    fixture.componentRef.setInput('draft', form);
    fixture.componentRef.setInput('disabled', true);
    await fixture.whenStable();
    const root: HTMLElement = fixture.nativeElement;
    expect(root.querySelectorAll('button')).toHaveLength(1);
    expect(root.querySelector('button')!.textContent.trim()).toBe('顯示下一期');
    expect(root.querySelectorAll('input[type=checkbox]')).toHaveLength(5);
    expect(root.querySelectorAll('input[type=radio]')).toHaveLength(2);
    expect(root.querySelectorAll('input:enabled, button:enabled')).toHaveLength(0);
  });

  it.each(['tenant', 'filter', 'property'])(
    'resets the draft after changing %s',
    async (change) => {
      await select('A05');
      await changeDraft();
      if (change === 'tenant') await select('A06');
      if (change === 'filter') page.selectView('expiring');
      if (change === 'property') page.selectProperty(lease.room.propertyId);
      await stable();
      expect(panel().textContent).toContain(change === 'tenant' ? 'A06 何文清' : 'A05 陳小華');
      expect(draft()).toEqual(['5800', true, '匯款', '2026-03-10']);
    },
  );

  it.each(['click', 'address'])(
    'keeps edits when only the left list reloads after selection by %s',
    async (via) => {
      if (via === 'click') {
        page.selectView('expiring');
        await stable();
        await select('A05');
      } else {
        await harness.navigateByUrl(
          '/workbench?view=expiring&room=' + lease.room.id + '&lease=' + lease.id,
        );
        await stable();
      }
      const before = listReads;
      await changeDraft();
      const roomPanel = harness
        .routeDebugElement!.query(By.directive(RoomPanel))
        .injector.get(RoomPanel);
      const { json: room } = replies['GET /api/v1/rooms/' + lease.room.id] as { json: Room };
      roomPanel.changed.emit(room);
      harness.detectChanges();
      expect(page.filteredRooms.list.hasValue()).toBe(true);
      expect(draft()).toEqual(['3000', false, '現金', '2026-03-01']);
      await stable();
      expect(listReads).toBeGreaterThan(before);
      expect(reads).toHaveLength(1);
      expect(draft()).toEqual(['3000', false, '現金', '2026-03-01']);
    },
  );
});
