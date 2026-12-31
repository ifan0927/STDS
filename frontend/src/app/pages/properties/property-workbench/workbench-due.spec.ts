import { provideLocationMocks } from '@angular/common/testing';
import {
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of } from 'rxjs';
import { collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { WorkbenchRow } from '../../../api/generated/client/model';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';
import { roomItem } from './workbench-items';

const rowsPath = 'GET /api/v1/workbench-rows';
const { items } = tabReplies[rowsPath](new URLSearchParams('page=1')).json;
function dueRow(
  number: string,
  overdueDays = 31,
  rentOutstanding = 17250,
  depositOutstanding = 11500,
): WorkbenchRow {
  const row = items.find((item) => item.room.number === number)!;
  return {
    ...row,
    due: { overdueDays, earliestDueDate: '2026-01-01', rentOutstanding, depositOutstanding },
  };
}

describe('due rows', () => {
  it.each([
    [0, '今日到期或逾期 7 天內', 'warning', '今日到期'],
    [7, '今日到期或逾期 7 天內', 'warning', '逾期 7 天'],
    [8, '逾期 8 至 30 天', 'warning', '逾期 8 天'],
    [30, '逾期 8 至 30 天', 'warning', '逾期 30 天'],
    [31, '逾期超過 30 天', 'error', '逾期 31 天'],
  ] as const)('groups and colours %i days overdue', (days, group, color, text) => {
    const item = roomItem(dueRow('A05', days), 'due', true);
    expect(item.group?.name).toBe(group);
    expect(item.status).toEqual({ color, text });
  });

  it.each([
    [17250, 0, '租金 $17,250'],
    [0, 11500, '押金 $11,500'],
    [17250, 11500, '租金 $17,250 押金 $11,500'],
  ] as const)('shows rent %i and deposit %i only when outstanding', (rent, deposit, amounts) => {
    const row = dueRow('A05', 52, rent, deposit);
    const item = roomItem(row, 'due', false);
    expect(item.text).toBe('A05 陳小華');
    expect(item.secondary).toBe(row.room.propertyDisplayName + ' ' + amounts);
  });
});

describe('workbench due view', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let before: string[];
  let after: string[];
  let paid: boolean;
  const stable = () => harness.fixture.whenStable();
  const root = () => harness.routeNativeElement!;
  const nextButton = () =>
    root().querySelector<HTMLButtonElement>(
      'nz-alert.ant-alert-success button, .ant-alert-success button',
    );
  const backend: HttpInterceptorFn = (req) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({
        allowedActions: ['leasing.room.list', 'leasing.room.view', 'leasing.lease.view'],
      });
    if (req.method === 'POST') {
      expect(req.url).toBe('/api/v1/leases/' + collectionLease().id + '/receipts');
      paid = true;
      return reply({ receipts: [{ id: '1', amount: 17400 }], allowedActions: [] });
    }
    if (req.url === '/api/v1/workbench-rows') {
      if (req.params.get('view') === 'due') {
        const rows = (paid ? after : before).map((number) => dueRow(number));
        return reply({ items: rows, page: 1, pageSize: 100, total: rows.length });
      }
      return reply(tabReplies[rowsPath](new URLSearchParams(req.params.toString())).json);
    }
    const lease = collectionLease();
    if (req.url === '/api/v1/leases/' + lease.id) {
      if (paid) {
        const count = after.includes('A05') ? 2 : 3;
        for (const charge of lease.charges.slice(0, count)) {
          charge.receivedAmount = charge.amountDue;
          charge.outstandingAmount = 0;
          charge.status = 'paid';
        }
      }
      return reply(lease);
    }
    const replies: Record<string, unknown> = tabReplies;
    return reply((replies['GET ' + req.url] as { json: unknown }).json);
  };

  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-03-10T04:00:00Z'));
    paid = false;
    before = ['A04', 'A05', 'A06', 'A07'];
    after = ['A04', 'A06', 'A07'];
    TestBed.configureTestingModule({
      providers: [
        provideLocationMocks(),
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
      ],
    });
    harness = await RouterTestingHarness.create();
  });
  afterEach(() => vi.useRealTimers());

  async function open(url = '/workbench?view=due') {
    page = await harness.navigateByUrl(url, PropertyWorkbenchPage);
    await stable();
  }

  it('requests due rows first in filter order and omits empty groups', async () => {
    await open();
    expect(
      [...root().querySelectorAll('nz-segmented label')].map((el) => el.textContent.trim()),
    ).toEqual(['待收', '快到期', '空房', '全部']);
    const list = root().querySelector('app-selectable-list')!;
    expect(list.textContent).toContain('待收 4 筆');
    expect(list.textContent).toContain('逾期超過 30 天');
    expect(list.textContent).not.toContain('逾期 8 至 30 天');
    expect(list.textContent).not.toContain('今日到期或逾期 7 天內');
  });

  it('keeps the receipt and next lease after paying a later lease opened by URL in full', async () => {
    const later = dueRow('A05');
    const earlier = {
      room: later.room,
      allowedActions: [],
      lease: {
        id: '0193f0a0-0000-7000-8000-000000001234',
        tenantName: '徐國華',
        startDate: '2025-01-01',
        endDate: '2025-12-31',
        status: 'expired' as const,
        daysToEnd: -69,
        hasNext: true,
      },
    };
    const original = tabReplies[rowsPath];
    const rows = vi.spyOn(tabReplies, rowsPath).mockImplementation((query) => {
      const result = original(query);
      // The collection detail fixture also reads the sample without paging parameters.
      if (!query.has('pageSize')) return result;
      const all = result.json.items.map((item) =>
        item.room.id === later.room.id ? { ...item, lease: earlier.lease } : item,
      );
      const found = query.has('roomId')
        ? [earlier, { room: later.room, lease: later.lease, allowedActions: [] }]
        : all;
      return { json: { ...result.json, items: found, total: found.length } };
    });
    try {
      await open(`/workbench?view=due&room=${later.room.id}&lease=${later.lease!.id}`);
      expect(page.selected()?.lease?.id).toBe(later.lease!.id);
      expect(
        page.scopeRooms.list.value()?.find((row) => row.room.id === later.room.id)?.lease?.id,
      ).toBe(earlier.lease.id);
      root().querySelector<HTMLButtonElement>('app-collection-panel button[type=submit]')!.click();
      await stable();
      expect(page.left().items.some((item) => item.text.startsWith('A05'))).toBe(false);
      expect(root().querySelector('.ant-alert-success')?.textContent).toContain(
        '已收 A05 陳小華 $17,400',
      );
      expect(nextButton()?.textContent.trim()).toBe('下一筆：A06 何文清');
    } finally {
      rows.mockRestore();
    }
  });

  it('retains the paid lease and next action when the room lookup is asynchronous', async () => {
    const { HttpHandler } = await import('@angular/common/http');
    const { delay } = await import('rxjs');
    const handler = TestBed.inject(HttpHandler);
    const handle = handler.handle.bind(handler);
    const later = dueRow('A05');
    const earlier = {
      room: later.room,
      lease: {
        id: '0193f0a0-0000-7000-8000-000000001234',
        tenantName: '徐國華',
        startDate: '2025-01-01',
        endDate: '2025-12-31',
        status: 'expired' as const,
        daysToEnd: -69,
        hasNext: true,
      },
      allowedActions: [],
    };
    const requests = vi.spyOn(handler, 'handle').mockImplementation((req) => {
      if (req.url !== '/api/v1/workbench-rows' || req.params.has('view')) return handle(req);
      const rows = req.params.has('roomId')
        ? [earlier, { room: later.room, lease: later.lease, allowedActions: [] }]
        : items.map((row) => (row.room.id === later.room.id ? earlier : row));
      const response = of(
        new HttpResponse({ body: { items: rows, page: 1, pageSize: 100, total: rows.length } }),
      );
      return req.params.has('roomId') ? response.pipe(delay(0)) : response;
    });
    try {
      await open(`/workbench?view=due&room=${later.room.id}&lease=${later.lease!.id}`);
      expect(page.selected()?.lease?.id).toBe(later.lease!.id);
      expect(
        page.scopeRooms.list.value()?.find((row) => row.room.id === later.room.id)?.lease?.id,
      ).toBe(earlier.lease.id);
      root().querySelector<HTMLButtonElement>('app-collection-panel button[type=submit]')!.click();
      await stable();
      expect(page.left().items.some((item) => item.text.startsWith('A05'))).toBe(false);
      expect(root().querySelector('.ant-alert-success')?.textContent).toContain(
        '已收 A05 陳小華 $17,400',
      );
      expect(nextButton()?.textContent.trim()).toBe('下一筆：A06 何文清');
    } finally {
      requests.mockRestore();
    }
  });

  it('shows the due empty state', async () => {
    before = [];
    await open();
    expect(root().textContent).toContain('沒有待收款項');
  });

  it.each(['', '?property=' + dueRow('A05').room.propertyId])(
    'defaults to all without view (%s)',
    async (query) => {
      await open('/workbench' + query);
      expect(page.current().value).toBe('all');
      expect(page.left().items.some((item) => item.text.startsWith('A05'))).toBe(true);
    },
  );

  async function collect() {
    page.selectRoom(page.left().items.find((item) => item.text.startsWith('A05'))!.id);
    await stable();
    expect(nextButton()).toBeNull();
    if (after.includes('A05')) {
      root().querySelector<HTMLInputElement>('#charge-2')!.click();
      await stable();
    }
    root().querySelector<HTMLButtonElement>('app-collection-panel button[type=submit]')!.click();
    await stable();
    expect(root().textContent).toContain('已收 A05');
  }

  it.each([
    {
      name: 'removed',
      initial: ['A04', 'A05', 'A06', 'A07'],
      remaining: ['A07', 'A04', 'A06'],
      next: 'A06 何文清',
    },
    {
      name: 'partly paid',
      initial: ['A04', 'A05', 'A06'],
      remaining: ['A06', 'A05', 'A04'],
      next: 'A06 何文清',
    },
    { name: 'last', initial: ['A06', 'A04', 'A05'], remaining: ['A04', 'A06'], next: 'A06 何文清' },
    {
      name: 'next removed',
      initial: ['A04', 'A05', 'A06', 'A07'],
      remaining: ['A04', 'A07'],
      next: 'A07 楊雅雯',
    },
  ])(
    'selects the next lease in pre-payment order when $name',
    async ({ initial, remaining, next }) => {
      before = initial;
      after = remaining;
      await open();
      await collect();
      expect(nextButton()?.textContent.trim()).toBe('下一筆：' + next);
      nextButton()!.click();
      await stable();
      expect(page.selected()?.room.number).toBe(next.split(' ')[0]);
      expect(TestBed.inject(Router).url).toContain('lease=' + page.selected()?.lease?.id);
      expect(root().textContent).not.toContain('已收 A05');
    },
  );

  it.each([true, false])('hides next for a sole tenant (still due: %s)', async (remains) => {
    before = ['A05'];
    after = remains ? before : [];
    await open();
    await collect();
    expect(nextButton()).toBeNull();
  });

  it.each(['all', 'expiring', 'search'])('hides next in %s', async (view) => {
    await open('/workbench?view=' + (view === 'search' ? 'due' : view));
    if (view === 'search') {
      page.selectSearch('A0');
      await stable();
    }
    await collect();
    expect(nextButton()).toBeNull();
  });
});
