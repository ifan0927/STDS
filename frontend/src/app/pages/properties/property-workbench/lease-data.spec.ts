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
import { workbenchReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { ViewState } from '../../../core/view-state';
import { workbenchRoutes } from '../workbench.routes';
import type { WalkthroughLease } from './lease-data';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('workbench lease and room tabs', () => {
  let harness: RouterTestingHarness;
  let page: PropertyWorkbenchPage;
  let change: (lease: WalkthroughLease) => void;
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

  const backend: HttpInterceptorFn = (req) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.url === '/api/v1/me')
      return reply({ allowedActions: ['leasing.room.list', 'leasing.room.view'] });
    if (req.url === '/api/v1/workbench-rows') {
      const { json } = workbenchReplies['GET /api/v1/workbench-rows'](
        new URLSearchParams(req.params.toString()),
      );
      for (const row of json.items) if (row.lease) change(row.lease);
      return reply(json);
    }
    const replies: Record<string, unknown> = workbenchReplies;
    const response = replies['GET ' + req.url] as { json: unknown };
    if (!response) throw new Error(req.url);
    return reply(response.json);
  };

  beforeEach(async () => {
    change = vi.fn();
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
    ['A05', '$11,600（已收，匯款，2026-01-10，林雅琪）'],
    ['A06', '$11,600（已收，現金，2026-02-27，林雅琪）'],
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
    ['A07', '租用中', 'success', ''],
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

  it('uses supplied amounts, count, total and period rows and exposes only a masked ID', async () => {
    change = ({ detail }) => {
      Object.assign(detail!, {
        monthlyRent: 7900,
        amountDue: 12345,
        periodCount: 7,
        totalAmount: 81111,
      });
      detail!.periods[2].amountDue = 4567;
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
    expect(text()).not.toContain('2026-03-10');
    right().querySelector<HTMLButtonElement>('button[aria-expanded=false]')!.click();
    await stable();
    expect(text()).toContain('2026-03-10');
    expect(text()).toContain('$4,567');
  });

  it('shows a 50-character tenant, two phones and 240 periods', async () => {
    await open();
    await pick('A02');
    expect(title().split(' ').at(-1)).toHaveLength(50);
    expect(text()).toContain('0912-345-678、02-2345-6789');
    expect(text()).toContain('240 期，合計 $1,392,000');
    right().querySelector<HTMLButtonElement>('button[aria-expanded=false]')!.click();
    await stable();
    expect(
      right().querySelectorAll('app-panel-table:first-of-type tbody tr.ant-table-row'),
    ).toHaveLength(240);
  });

  it('visits the next tenant and returns to the current one on Back', async () => {
    await open();
    await pick('A07');
    const address = url();
    expect(text()).toContain('周惠如');
    expect(text()).toContain('林家安');
    right().querySelectorAll<HTMLAnchorElement>('app-row-actions a')[1].click();
    await stable();
    expect(title()).toBe('和安大樓 A07 林家安');
    expect(active()).toBe('租約');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(address));
    await stable();
    expect(title()).toBe('和安大樓 A07 楊雅雯');
  });

  it('displays only the final selection after rapid clicks', async () => {
    await open();
    await pick('A05');
    rows()[1].click();
    rows()[5].click();
    await stable();
    expect(title()).toBe('和安大樓 A06 何文清');
    expect(text()).toContain('現金');
    expect(text()).not.toMatch(/匯款|240 期|陳小華/);
  });

  const states: [ViewState, string][] = [
    [{ kind: 'loading' }, '載入中'],
    [{ kind: 'error', message: '無法讀取租約' }, '無法讀取租約'],
    [{ kind: 'forbidden' }, '您沒有檢視此頁的權限'],
    [{ kind: 'notFound', title: '找不到此租約' }, '找不到此租約'],
  ];
  it.each(states)('keeps room data usable during %o', async (state, message) => {
    change = (lease) => {
      delete lease.detail;
      lease.state = state;
    };
    await open();
    await pick('A05');
    expect(text()).toContain(message);
    await tab('房間資料');
    expect(text()).toContain('冷氣、冰箱');
    expect(text()).not.toContain(message);
  });
});
