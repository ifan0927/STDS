import { provideLocationMocks } from '@angular/common/testing';
import {
  HttpResponse,
  HttpErrorResponse,
  HttpHeaders,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of, Subject } from 'rxjs';
import { leaseDetails, tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails, LeaseReceipt } from '../../../api/generated/client/model';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench receipts', () => {
  const rows = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1')).json.items;
  const occupied = rows.find((row) => row.room.number === 'A05')!;
  const vacant = rows.find((row) => row.room.number === 'A10')!;
  let data: LeaseDetails;
  let harness: RouterTestingHarness;
  let pending: Subject<HttpResponse<LeaseDetails>> | undefined;
  const panel = () =>
    harness.routeNativeElement!.querySelector('app-grid-item:last-child app-panel:last-child')!;
  const content = () => panel().textContent.replace(/\s+/g, ' ').trim();
  const open = async (row = occupied, tab = 'receipts') => {
    await harness.navigateByUrl(
      '/workbench?room=' + row.room.id + '&tab=' + tab,
      PropertyWorkbenchPage,
    );
    await harness.fixture.whenStable();
  };
  function receipt(index: number, chargeId: string): LeaseReceipt {
    const charge = data.charges.find((item) => item.id === chargeId)!;
    return {
      id: String(index),
      chargeId,
      kind: charge.kind,
      cycle: charge.cycle,
      startDate: charge.startDate,
      endDate: charge.endDate,
      amount: 5800,
      method: 'transfer',
      handlerName: '陳小美',
      receivedDate: '2026-12-23',
      recordedAt: '2026-12-23T03:00:00Z',
      allowedActions: [],
      isSettlement: false,
    };
  }
  beforeEach(async () => {
    data = leaseDetails(occupied.lease!, occupied.room);
    pending = undefined;
    const backend: HttpInterceptorFn = (req) => {
      const reply = (body: unknown) => of(new HttpResponse({ body }));
      if (req.url === '/api/v1/me')
        return reply({ allowedActions: ['leasing.room.list', 'leasing.room.view'] });
      if (req.url === '/api/v1/workbench-rows')
        return reply(
          tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams(req.params.toString())).json,
        );
      if (req.url === '/api/v1/leases/' + data.id) return pending ?? reply(data);
      const replies: Record<string, unknown> = tabReplies;
      return reply((replies['GET ' + req.url] as { json: unknown }).json);
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideLocationMocks(),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
      ],
    });
    harness = await RouterTestingHarness.create();
  });

  it('writes the receipts tab to the URL and shows an empty history', async () => {
    await open(occupied, 'lease');
    [...panel().querySelectorAll<HTMLElement>('[role=tab]')]
      .find((el) => el.textContent.trim() === '繳款紀錄')!
      .click();
    await harness.fixture.whenStable();
    expect(TestBed.inject(Router).url).toContain('tab=receipts');
    expect(content()).toContain('沒有繳款紀錄');
  });
  it('shows a vacant room on a direct receipts link', async () => {
    await open(vacant);
    expect(content()).toContain('此房間目前沒有租約');
    expect(content()).not.toContain('沒有繳款紀錄');
  });
  it('shows lease loading and failure in the receipts panel', async () => {
    pending = new Subject();
    const navigation = open();
    await vi.waitFor(() => expect(content()).toContain('載入中'));
    pending.error(
      new HttpErrorResponse({
        status: 500,
        error: { type: 'about:blank', status: 500, code: 'internal', title: '無法讀取租約' },
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
      }),
    );
    await navigation;
    await harness.fixture.whenStable();
    expect(content()).toContain('無法讀取租約');
    expect(content()).not.toContain('沒有繳款紀錄');
  });
  it('keeps backend order including voids, matching periods and deposits by charge ID', async () => {
    data.cycle = 'quarterly';
    const rent = data.charges[1];
    rent.cycle = 'quarterly';
    rent.startDate = '2026-11-01';
    rent.endDate = '2027-01-31';
    data.receipts = [
      { ...receipt(3, rent.id), recordedAt: '2026-12-23T04:00:00Z' },
      {
        ...receipt(1, data.charges.at(-1)!.id),
        method: 'cash',
        receivedDate: '2026-01-08',
        recordedAt: '2026-01-08T03:00:00Z',
        amount: 11600,
      },
      {
        ...receipt(2, rent.id),
        amount: 5720,
        receivedDate: '2026-12-20',
        recordedAt: '2026-12-24T01:00:00Z',
        voidedByName: '林雅琪',
        voidedAt: '2026-12-24T02:12:00Z',
        reason: '金額誤植',
      },
    ];
    await open();
    const items = [...panel().querySelectorAll('tbody tr')];
    const cells = (i: number) =>
      [...items[i].querySelectorAll('td')].map((td) => td.textContent.replace(/\s+/g, '').trim());
    expect(items).toHaveLength(4);
    expect([cells(0)[0], cells(1)[0], cells(2)[0]]).toEqual(
      data.receipts.map((receipt) => receipt.receivedDate),
    );
    expect(cells(0)).toEqual([
      '2026-12-23',
      '季繳租金2026-11-01至2027-01-31',
      '匯款',
      '$5,800',
      '陳小美',
      '',
    ]);
    expect(items[0].querySelector('del')).toBeNull();
    expect(cells(1)).toEqual(['2026-01-08', '押金', '現金', '$11,600', '陳小美', '']);
    expect(items[2].querySelector('del')?.textContent).toBe('$5,720');
    expect(cells(2)[5]).toBe('已作廢');
    expect(items[3].textContent.trim()).toBe('林雅琪 於 2026-12-24 10:12 作廢，原因：金額誤植');
  });

  it.each([
    [0, 11600, '未收'],
    [11600, 0, '已收 $11,600'],
    [5000, 6600, '已收 $5,000，未收 $6,600'],
    [5000, 0, '已收 $5,000'],
  ] as const)(
    'shows deposit received %i and outstanding %i',
    async (received, outstanding, label) => {
      const deposit = data.charges.at(-1)!;
      data.deposit.receivedAmount = received;
      deposit.outstandingAmount = outstanding;
      deposit.receivedAmount = received;
      if (received === 5000) {
        deposit.status = outstanding ? 'partial' : 'settled';
        data.receipts = [{ ...receipt(1, deposit.id), amount: received, isSettlement: false }];
      }
      await open(occupied, 'lease');
      expect(panel().querySelectorAll('.ant-descriptions-item-content')[5].textContent.trim()).toBe(
        `$11,600（${label}）`,
      );
    },
  );
});
