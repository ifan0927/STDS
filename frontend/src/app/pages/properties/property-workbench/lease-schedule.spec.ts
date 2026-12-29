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
import { leaseDetails, tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { WorkbenchLease } from '../../../api/generated/client/model';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench rent schedule and other leases', () => {
  const rows = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1')).json.items;
  const [first, long] = rows;
  const current = leaseDetails(first.lease!, first.room);
  const [past, future] = current.otherLeases;
  const next: WorkbenchLease = { ...future, daysToEnd: 368, hasNext: false };
  const roomRows = [
    { ...first, lease: { ...past, daysToEnd: -368, hasNext: true } },
    first,
    { ...first, lease: next },
  ];
  let harness: RouterTestingHarness;
  const root = () => harness.routeNativeElement!;
  const panel = () => root().querySelector('app-lease-data')!;
  const toggle = () => panel().querySelector<HTMLButtonElement>('button[aria-expanded]')!;
  const table = () => panel().querySelector<HTMLElement>('app-panel-table')!;
  const selected = () => root().querySelector('[role=option][aria-selected=true]')?.textContent;
  const url = () => TestBed.inject(Router).url;
  const stable = () => harness.fixture.whenStable();
  const cells = (selector: string) =>
    [...table().querySelectorAll(selector)].map((el) => el.textContent.trim());

  async function open(row = first, search?: string) {
    const detail = leaseDetails(row.lease!, row.room);
    detail.rentCharges[0] = {
      startDate: '2025-12-26',
      endDate: '2026-01-25',
      dueDate: '2025-12-24',
      amountDue: 4137,
    };
    const backend: HttpInterceptorFn = (req) => {
      const reply = (body: unknown) => of(new HttpResponse({ body }));
      if (req.url === '/api/v1/me')
        return reply({ allowedActions: ['leasing.room.list', 'leasing.room.view'] });
      if (req.url === '/api/v1/workbench-rows') {
        const leases = row === first ? roomRows : [row];
        const q = req.params.get('q');
        let items = leases;
        if (!req.params.has('roomId')) {
          if (!q) items = leases.slice(0, 1);
          else if (q !== row.room.number)
            items = leases.filter((item) => item.lease?.tenantName === q);
        }
        return reply({ items, total: items.length, page: 1, pageSize: 100 });
      }
      if (req.url === '/api/v1/leases/' + detail.id) return reply(detail);
      if (req.url === '/api/v1/leases/' + next.id) return reply(leaseDetails(next, row.room));
      const replies: Record<string, unknown> = tabReplies;
      const response = replies['GET ' + req.url] as { json: unknown };
      return reply(response.json);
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
    TestBed.inject(Router).setUpLocationChangeListener();
    const page = await harness.navigateByUrl(
      '/workbench?room=' + row.room.id + '&lease=' + detail.id,
      PropertyWorkbenchPage,
    );
    await stable();
    if (search) {
      page.selectSearch(search);
      await stable();
    }
  }

  it('toggles the schedule and reads period, due date and amount directly from the response', async () => {
    await open();
    expect(toggle().textContent.trim()).toBe('顯示各期明細');
    expect(toggle().getAttribute('aria-expanded')).toBe('false');
    expect(panel().textContent).not.toContain('期別');
    toggle().click();
    await stable();
    expect(toggle().textContent.trim()).toBe('隱藏各期明細');
    expect(toggle().getAttribute('aria-expanded')).toBe('true');
    expect(cells('th')).toEqual(['期別', '應繳日', '應繳']);
    expect(cells('tbody tr')).toHaveLength(12);
    expect(cells('tbody tr:first-child td')).toEqual([
      '2025-12-26 至 2026-01-25',
      '2025-12-24',
      '$4,137',
    ]);
    toggle().click();
    await stable();
    expect(toggle().getAttribute('aria-expanded')).toBe('false');
    expect(panel().textContent).not.toContain('期別');
  });

  it('bounds 240 rows with sticky headers and omits an empty other leases section', async () => {
    await open(long);
    expect(panel().textContent).not.toContain('此房間的其他租約');
    expect(table()).toBeNull();
    toggle().click();
    await stable();
    expect(cells('tbody tr')).toHaveLength(240);
    expect(table().style.maxHeight).toBe('535px');
    expect(table().style.overflowY).toBe('auto');
    const header = table().querySelector('thead tr')!;
    expect(getComputedStyle(header).position).toBe('sticky');
    expect(getComputedStyle(header).top).toBe('0px');
  });

  it('uses person width, ellipsis and a full title with all four columns', async () => {
    await open();
    expect(panel().textContent).toContain('此房間的其他租約');
    expect(cells('th')).toEqual(['房客', '租期', '狀態', '操作']);
    expect([...table().querySelectorAll('th')].map((th) => th.getAttribute('appColumn'))).toEqual([
      'person',
      'dateRange',
      'status',
      'oneAction',
    ]);
    const widths = Array.from(table().querySelectorAll('th'), (th) => th.style.width);
    expect(widths).toEqual(['176px', '224px', '96px', '']);
    const tenant = table().querySelector('td')!;
    expect(tenant.title).toBe(past.tenantName);
    expect(tenant.classList.contains('ant-table-cell-ellipsis')).toBe(true);
    expect(cells('tbody tr:last-child td')).toEqual([
      future.tenantName,
      '2027-01-01 至 2027-12-31',
      '未開始',
      '檢視',
    ]);
  });

  it('shows expired and upcoming leases in secondary text without tags', async () => {
    await open();
    expect(cells('td .ant-typography-secondary')).toEqual(['已到期', '未開始']);
    expect(table().querySelector('nz-tag')).toBeNull();
  });

  for (const visible of [true, false]) {
    it(`switches in one click and restores the original lease on Back (listed: ${visible})`, async () => {
      await open(first, visible ? first.room.number : first.lease!.tenantName);
      const original = url();
      toggle().click();
      await stable();
      panel().querySelectorAll<HTMLButtonElement>('app-row-actions button')[1].click();
      await stable();
      expect(url()).toContain('lease=' + next.id);
      expect(root().querySelector('.ant-card-head-title')!.textContent).toContain(next.tenantName);
      expect(toggle().getAttribute('aria-expanded')).toBe('false');
      if (visible) expect(selected()).toContain(next.tenantName);
      else expect(selected()).toBeUndefined();
      TestBed.inject(Location).back();
      await vi.waitFor(() => expect(url()).toBe(original));
      await stable();
      expect(selected()).toContain(first.lease!.tenantName);
      expect(panel().textContent).toContain('此房間的其他租約');
      expect(toggle().getAttribute('aria-expanded')).toBe('false');
    });
  }
});
