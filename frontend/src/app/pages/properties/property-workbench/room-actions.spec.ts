import {
  HttpHeaders,
  HttpResponse,
  provideHttpClient,
  withInterceptors,
  type HttpInterceptorFn,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { By } from '@angular/platform-browser';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';
import { of } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import type { PropertyListItem, Room, RoomListItem } from '../../../api/generated/client/model';
import { RoomForm } from '../room-form/room-form';
import { leaseDetails, tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import { routes } from '../../../app.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

const property = '0193f111-0000-7000-8000-000000000001';
const managed = '0193f111-0000-7000-8000-000000000002';
const id = (number: string) => '0193f111-0000-7000-8000-000000000' + number;
const edit = (number: string) => '/workbench/rooms/' + id(number) + '/edit';
const scope = '?property=' + property;
const at = (number: string) => '/workbench' + scope + '&room=' + id(number);
const reason = '已有租約或抄表紀錄，不能刪除';
const failed = '暫時無法操作房間，請稍後再試。';
const page = (items: unknown[]) => ({ items, page: 1, pageSize: 100, total: items.length });
const roomsUrl = '/api/v1/rooms';
const deleteAction = 'leasing.room.delete';
const update = 'leasing.room.update';
const deactivate = 'leasing.room.deactivate';
const restore = 'leasing.room.restore';
const create = 'leasing.room.create';

function record(number: string, staff = false): Room {
  return {
    id: id(number),
    propertyId: property,
    propertyDisplayName: '山景大樓',
    number,
    type: 'suite',
    floor: '2 樓',
    status: 'rentable',
    note: '',
    hasMeter: true,
    voidedLeases: [],
    facilities: [],
    rents: [{ cycle: 'monthly', monthlyRent: 8500, billingHalfMonths: 2, amountDue: 8500 }],
    allowedActions:
      staff || number === '204' ? [update, deactivate] : [update, deactivate, deleteAction],
    blockedActions: !staff && number === '204' ? [{ action: deleteAction, reason }] : [],
  };
}

function listItem(room: Room): RoomListItem {
  return {
    id: room.id,
    propertyId: room.propertyId,
    propertyDisplayName: room.propertyDisplayName,
    number: room.number,
    type: room.type,
    floor: room.floor,
    status: room.status,
    allowedActions: room.allowedActions,
    blockedActions: room.blockedActions,
  };
}

describe('room actions', () => {
  let harness: RouterTestingHarness;
  let http: HttpTestingController;
  let rooms: Room[];
  let staff: boolean;
  let pauseSearch: boolean;
  let leasedRoom: Room | undefined;
  const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
  const lease = json.items.find((row) => row.room.number === 'A05')!.lease!;
  let canCreate: boolean;
  let properties: PropertyListItem[];
  beforeEach(() => {
    properties = [
      {
        id: managed,
        address: '海景路 1 號',
        landlordId: id('101'),
        landlordName: '海景置業',
        displayName: '海景大樓',
        status: 'managed',
        allowedActions: [create],
        blockedActions: [],
      },
      {
        id: property,
        address: '山景路 2 號',
        landlordId: id('102'),
        landlordName: '山景置業',
        displayName: '山景大樓',
        status: 'ended',
        allowedActions: [],
        blockedActions: [{ action: create, reason: '此物業已結束代管，不能新增房間' }],
      },
    ];
  });

  const reads: HttpInterceptorFn = (req, next) => {
    if (req.method !== 'GET') return next(req);
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    switch (req.url) {
      case '/api/v1/me':
        return reply({
          userId: id('001'),
          email: 'room@example.test',
          displayName: '陳小明',
          roles: [staff ? 'leasing_staff' : 'admin'],
          allowedActions: [
            'leasing.room.list',
            'leasing.room.view',
            update,
            ...(canCreate ? [create] : []),
          ],
        });
      case '/api/v1/facilities':
        return reply(page([]));
      case '/api/v1/properties':
        return reply(page(properties));
      case '/api/v1/workbench-rows':
      case roomsUrl: {
        const q = req.params.get('q') ?? '';
        if (q && pauseSearch) return next(req);
        const owner = req.params.get('propertyId');
        const matches = rooms.filter(
          (room) => (!owner || room.propertyId === owner) && room.number.includes(q),
        );
        if (req.url === roomsUrl) return reply(page(matches.map(listItem)));
        if (req.params.has('view')) return next(req);
        return reply(
          page(
            matches.map(({ id, number, propertyId, propertyDisplayName, status }) => ({
              room: { id, number, propertyId, propertyDisplayName, status },
              lease: leasedRoom?.id === id ? lease : undefined,
              allowedActions: [],
            })),
          ),
        );
      }
      default: {
        if (leasedRoom && req.url === '/api/v1/leases/' + lease.id)
          return reply(leaseDetails(lease, leasedRoom));
        const room = rooms.find((item) => req.url === roomsUrl + '/' + item.id);
        return room ? reply(room) : next(req);
      }
    }
  };

  function reject(method: string, path: string, status = 500, title = failed) {
    const code = status === 409 ? 'leasing.room_leased' : 'internal';
    http.expectOne({ method, url: roomsUrl + '/' + path }).flush(
      { type: 'about:blank', title, status, code },
      {
        status,
        statusText: 'Error',
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
      },
    );
  }

  const root = () => harness.routeNativeElement!;
  const field = (selector: string) => root().querySelector<HTMLInputElement>(selector)!;
  const url = () => TestBed.inject(Router).url;
  const stable = () => harness.fixture.whenStable();
  const button = (text: string) =>
    [...root().querySelectorAll('button')].find((item) => item.textContent.trim() === text);

  beforeEach(async () => {
    canCreate = true;
    staff = false;
    leasedRoom = undefined;
    pauseSearch = false;
    rooms = ['203', '204', '205'].map((number) => record(number));
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          routes
            .flatMap((route) => route.children ?? [])
            .filter((route) => route.path?.startsWith('workbench')),
          withComponentInputBinding(),
        ),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([reads])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  async function confirm(verb: string, number: string, consequence: string) {
    button(verb)!.click();
    await stable();
    const dialog = document.querySelector('[role=dialog]')!;
    expect(dialog.textContent).toContain(`確定要${verb} 山景大樓 ${number} 嗎？`);
    expect(dialog.textContent).toContain(consequence);
    const ok = dialog.querySelector<HTMLButtonElement>('button.ant-btn-primary')!;
    expect(ok.textContent.trim()).toBe(verb);
    expect(ok.classList.contains('ant-btn-dangerous')).toBe(verb === '刪除');
    http.expectNone((req) => req.method !== 'GET');
    ok.click();
    TestBed.tick();
  }

  function fill(selector: string, value: string) {
    const input = field(selector);
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it.each(['vacant', 'expiring'])('reloads %s and count after deactivation', async (view) => {
    const label = view === 'vacant' ? '空房' : '快到期';
    const filtered = () =>
      http.expectOne(
        (req) => req.url === '/api/v1/workbench-rows' && req.params.get('view') === view,
      );
    await harness.navigateByUrl(at('203') + '&view=' + view);
    (await vi.waitFor(filtered)).flush(page([{ room: listItem(rooms[0]), allowedActions: [] }]));
    await stable();
    expect(root().textContent).toContain(`${label} 1 筆`);
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    http
      .expectOne({ method: 'POST', url: roomsUrl + '/' + id('203') + '/deactivate' })
      .flush({ ...rooms[0], status: 'inactive', allowedActions: [restore] });
    (await vi.waitFor(filtered)).flush(page([]));
    await stable();
    expect(root().querySelectorAll('[role=option]')).toHaveLength(0);
    expect(root().textContent).toContain(`${label} 0 筆`);
  });

  it('queues the filtered reload when deactivation succeeds during a refresh', async () => {
    const filtered = () =>
      http.expectOne(
        (req) => req.url === '/api/v1/workbench-rows' && req.params.get('view') === 'vacant',
      );
    const workbench = await harness.navigateByUrl(
      at('203') + '&view=vacant',
      PropertyWorkbenchPage,
    );
    const vacant = page([{ room: listItem(rooms[0]), allowedActions: [] }]);
    (await vi.waitFor(filtered)).flush(vacant);
    await stable();
    const list = field('[role=listbox]');
    list.scrollTop = 36;
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    const refresh = workbench.refresh();
    const first = await vi.waitFor(filtered);
    http
      .expectOne({ method: 'POST', url: roomsUrl + '/' + id('203') + '/deactivate' })
      .flush({ ...rooms[0], status: 'inactive', allowedActions: [restore] });
    TestBed.tick();
    expect(first.cancelled).toBe(false);
    expect(field('[role=listbox]')).toBe(list);
    expect(list.scrollTop).toBe(36);
    expect(root().textContent).not.toContain('正在讀取房間');
    first.flush(vacant);
    expect(await refresh).toBe(false);
    const second = await vi.waitFor(filtered);
    expect(field('[role=listbox]')).toBe(list);
    expect(list.scrollTop).toBe(36);
    second.flush(page([]));
    await stable();
    expect(root().textContent).toContain('空房 0 筆');
  });

  it('updates both panels under search and shares the selection with edit', async () => {
    await harness.navigateByUrl(at('203'));
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    fill('[type=search]', '203');
    field('[type=search]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await stable();
    expect(root().querySelectorAll('[role=option]')).toHaveLength(1);
    expect(root().textContent).not.toContain('刪除');
    expect(button('恢復')).toBeUndefined();
    expect(button('停用')!.classList).not.toContain('ant-btn-dangerous');
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    rooms[0] = { ...rooms[0], status: 'inactive', allowedActions: [update, restore, deleteAction] };
    http
      .expectOne({ method: 'POST', url: roomsUrl + '/' + id('203') + '/deactivate' })
      .flush(rooms[0]);
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已停用 山景大樓 203'));
    await vi.waitFor(() => expect(document.querySelector('[role=dialog]')).toBeNull());
    await stable();
    expect(url()).toBe(at('203'));
    expect(field('[role=option][aria-selected=true]').textContent).toContain('已停用');
    expect(field('nz-descriptions').textContent).toContain('已停用');
    expect(button('停用')).toBeUndefined();
    field('a[href*="/edit"]').click();
    await stable();
    expect(field('#number').value).toBe('203');
    field('form a').click();
    await stable();
    expect(button('恢復')!.classList).not.toContain('ant-btn-dangerous');
    await confirm('恢復', '203', '恢復後可以再出租。');
    http
      .expectOne({ method: 'POST', url: roomsUrl + '/' + id('203') + '/restore' })
      .flush(record('203'));
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已恢復 山景大樓 203'));
    await stable();
    expect(field('[role=option][aria-selected=true]').textContent).not.toContain('已停用');
    expect(field('nz-descriptions').textContent).toContain('啟用中');
    expect(url()).toBe(at('203'));
  });

  it('ignores a second press while a status change is in flight', async () => {
    await harness.navigateByUrl(at('203'));
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    const pending = http.expectOne({
      method: 'POST',
      url: roomsUrl + '/' + id('203') + '/deactivate',
    });
    const open = vi.spyOn(harness.routeDebugElement!.injector.get(ConfirmDialog), 'open');
    const control = button('停用')!;
    expect(control.disabled).toBe(true);
    control.click();
    // Dispatch directly too, bypassing the native disabled button to exercise the guard.
    control.dispatchEvent(new MouseEvent('click'));
    TestBed.tick();
    expect(open).not.toHaveBeenCalled();
    http.expectNone((req) => req.method === 'POST');
    pending.flush({ ...rooms[0], status: 'inactive', allowedActions: [restore] });
    await stable();
    expect(button('恢復')!.disabled).toBe(false);
  });

  it('restarts a pending search when the server changes the room', async () => {
    await harness.navigateByUrl(at('203'));
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    pauseSearch = true;
    fill('[type=search]', '203');
    field('[type=search]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    const search = () => http.expectOne((req) => req.params.get('q') === '203');
    const first = await vi.waitFor(search);
    const changed: Room = { ...rooms[0], status: 'inactive', allowedActions: [update] };
    http
      .expectOne({ method: 'POST', url: roomsUrl + '/' + id('203') + '/deactivate' })
      .flush(changed);
    const second = await vi.waitFor(search);
    expect(first.cancelled).toBe(true);
    second.flush(page([{ room: listItem(changed), allowedActions: [] }]));
    await stable();
    expect(field('[role=option][aria-selected=true]').textContent).toContain('已停用');
    expect(button('停用')).toBeUndefined();
    expect(button('恢復')).toBeUndefined();
  });

  const leaseReason = '後端回傳的停用限制（租約 A）';
  function addLease() {
    rooms[1] = {
      ...rooms[1],
      allowedActions: [update],
      blockedActions: [...rooms[1].blockedActions, { action: deactivate, reason: leaseReason }],
    };
  }

  it('shows the exact deactivation reason on hover and focus and blocks clicks', async () => {
    addLease();
    await harness.navigateByUrl(at('204'));
    const control = field('app-action-button [aria-disabled=true][aria-label="停用"]');
    expect(button('停用')!.disabled).toBe(true);
    const tooltip = () => document.querySelector('.ant-tooltip-inner')?.textContent;
    control.dispatchEvent(new MouseEvent('mouseenter'));
    await stable();
    expect(tooltip()).toBe(leaseReason);
    control.dispatchEvent(new MouseEvent('mouseleave'));
    await stable();
    expect(tooltip()).toBeUndefined();
    control.focus();
    await stable();
    expect(tooltip()).toBe(leaseReason);
    control.click();
    button('停用')!.click();
    await stable();
    expect(document.querySelector('[role=dialog]')).toBeNull();
    http.expectNone((req) => req.method !== 'GET');
  });

  it('hides both status actions without permission', async () => {
    rooms[1].allowedActions = [update];
    await harness.navigateByUrl(at('204'));
    expect(field('nz-descriptions').textContent).toContain('啟用中');
    expect(button('停用')).toBeUndefined();
    expect(button('恢復')).toBeUndefined();
  });

  it('replaces the vacant row, title and lease tab together after a blocked deactivation', async () => {
    await harness.navigateByUrl(at('204'));
    const selected = () => field('[role=option][aria-selected=true]').textContent;
    field('[role=listbox]').scrollTop = 36;
    expect(selected()).toContain('204 空房');
    expect(root().textContent).toContain('此房間目前沒有租約');
    await confirm('停用', '204', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    addLease();
    leasedRoom = rooms[1];
    const detail = leaseDetails(lease, leasedRoom);
    reject('POST', id('204') + '/deactivate', 409, '租約已新增');
    await stable();
    expect(selected()).toContain('204 陳小華');
    expect(field('[role=listbox]').scrollTop).toBe(36);
    expect(field('app-grid-item:last-child .ant-card-head-title').textContent).toContain(
      '山景大樓 204 陳小華',
    );
    expect(field('app-lease-data').textContent).toContain(detail.tenant.phones[0]);
    expect(root().textContent).not.toContain('此房間目前沒有租約');
    Array.from(root().querySelectorAll<HTMLElement>('[role=tab]'))
      .find((tab) => tab.textContent.trim() === '房間資料')!
      .click();
    await stable();
    expect(button('停用')!.disabled).toBe(true);
  });

  it('shows the rejection and reloads the room when a lease is added during confirmation', async () => {
    await harness.navigateByUrl(at('204'));
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    const read = vi.spyOn(TestBed.inject(LeasingService), 'getRoom');
    await confirm('停用', '204', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    addLease();
    reject('POST', id('204') + '/deactivate', 409, '租約已新增');
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith('租約已新增'));
    await vi.waitFor(() => expect(document.querySelector('[role=dialog]')).toBeNull());
    await stable();
    expect(read).toHaveBeenCalledWith(id('204'));
    expect(button('停用')!.disabled).toBe(true);
    field('[aria-disabled=true][aria-label="停用"]').focus();
    await stable();
    expect(document.querySelector('.ant-tooltip-inner')?.textContent).toBe(leaseReason);
  });

  it('does not reload room 203 when deactivation of room 204 hits a lease conflict', async () => {
    await harness.navigateByUrl(at('204'));
    await confirm('停用', '204', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    await harness.navigateByUrl(at('203'));
    await stable();
    expect(field('[role=option][aria-selected=true]').textContent).toContain('203');
    const read = vi.spyOn(TestBed.inject(LeasingService), 'getRoom');
    addLease();
    reject('POST', id('204') + '/deactivate', 409, '租約已新增');
    await stable();
    expect(read).not.toHaveBeenCalled();
    expect(button('停用')!.disabled).toBe(false);

    await harness.navigateByUrl(at('204'));
    await stable();
    expect(read).toHaveBeenCalledWith(id('204'));
    expect(button('停用')!.disabled).toBe(true);
    field('[aria-disabled=true][aria-label="停用"]').focus();
    await stable();
    expect(document.querySelector('.ant-tooltip-inner')?.textContent).toBe(leaseReason);
  });

  it.each([0, 409, 500])(
    'does not reload after another deactivation failure (%s)',
    async (status) => {
      await harness.navigateByUrl(at('203'));
      const read = vi.spyOn(TestBed.inject(LeasingService), 'getRoom');
      await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
      const request = http.expectOne({
        method: 'POST',
        url: roomsUrl + '/' + id('203') + '/deactivate',
      });
      if (status === 0) request.error(new ProgressEvent('error'));
      else
        request.flush(
          { type: 'about:blank', title: failed, status, code: 'other' },
          { status, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
        );
      await vi.waitFor(() => expect(document.querySelector('[role=dialog]')).toBeNull());
      await stable();
      expect(read).not.toHaveBeenCalled();
      expect(button('停用')!.disabled).toBe(false);
    },
  );

  it('keeps both panels unchanged on failure', async () => {
    await harness.navigateByUrl(at('205'));
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    await confirm('停用', '205', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    reject('POST', id('205') + '/deactivate');
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith(failed));
    expect(field('[role=option][aria-selected=true]').textContent.trim()).toBe('205 空房');
    expect(field('nz-descriptions').textContent).toContain('啟用中');
    expect(button('恢復')).toBeUndefined();
  });

  it('keeps an inactive room selected when restore fails', async () => {
    rooms[0] = { ...rooms[0], status: 'inactive', allowedActions: [restore] };
    await harness.navigateByUrl(at('203'));
    expect(root().querySelector('a[href*="/edit"]')).toBeNull();
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    await confirm('恢復', '203', '恢復後可以再出租。');
    reject('POST', id('203') + '/restore');
    await stable();
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith(failed));
    expect(field('[role=option][aria-selected=true]').textContent).toContain('已停用');
    expect(field('nz-descriptions').textContent).toContain('已停用');
    expect(button('恢復')).toBeDefined();
    expect(button('恢復')!.disabled).toBe(false);
    expect(url()).toBe(at('203'));
  });

  it('locks both actions and fields until failure without losing edits', async () => {
    await harness.navigateByUrl(edit('205'));
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    fill('#number', '306');
    fill('#note', '未儲存');
    await confirm('刪除', '205', '刪除後無法復原。');
    function locked(expected: boolean) {
      for (const name of ['儲存', '刪除']) expect(button(name)!.disabled).toBe(expected);
      for (const selector of [
        '#number',
        '#floor',
        '#note',
        '#areaHundredths',
        '[aria-label="月繳月租金"]',
      ])
        expect(field(selector).disabled).toBe(expected);
    }
    locked(true);
    reject('DELETE', id('205'));
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith(failed));
    await stable();
    locked(false);
    expect(field('#number').value).toBe('306');
    expect(field('#note').value).toBe('未儲存');
    expect(url()).toBe(edit('205'));
  });

  it.each(['', scope])('clears the deleted room and preserves scope %s', async (query) => {
    await harness.navigateByUrl('/workbench' + query + (query ? '&' : '?') + 'room=' + id('203'));
    field('a[href*="/edit"]').click();
    await stable();
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    await confirm('刪除', '203', '刪除後無法復原。');
    rooms = rooms.filter((room) => room.number !== '203');
    http
      .expectOne({ method: 'DELETE', url: roomsUrl + '/' + id('203') })
      .flush(null, { status: 204, statusText: 'No Content' });
    await vi.waitFor(() => expect(url()).toBe('/workbench' + query));
    await stable();
    expect(success).toHaveBeenCalledWith('已刪除 山景大樓 203');
    expect(root().textContent).toContain('請從左側選擇房間');
    expect(field('[role=listbox]').textContent).not.toContain('203');
    expect(field('[role=listbox]').textContent).toContain('204');
  });

  it.each([
    [edit('204'), '刪除', reason],
    [at('203'), '新增房間', '此物業已結束代管，不能新增房間'],
  ])('explains the disabled action on hover and focus at %s', async (path, label, message) => {
    await harness.navigateByUrl(path);
    const control = field(`[aria-disabled=true][aria-label="${label}"]`);
    expect(button(label)!.disabled).toBe(true);
    const tooltip = () => document.querySelector('.ant-tooltip-inner')?.textContent;
    control.dispatchEvent(new MouseEvent('mouseenter'));
    await stable();
    expect(tooltip()).toBe(message);
    control.dispatchEvent(new MouseEvent('mouseleave'));
    await stable();
    expect(tooltip()).toBeUndefined();
    control.focus();
    await stable();
    expect(tooltip()).toBe(message);
  });

  it.each(['203', '204'])('omits deletion and its reason for staff editing %s', async (number) => {
    staff = true;
    rooms = rooms.map((room) => record(room.number, true));
    await harness.navigateByUrl(edit(number));
    const form = harness.routeDebugElement!.query(By.directive(RoomForm)).injector.get(RoomForm);
    const room = form.room()!;
    expect(room.number).toBe(number);
    expect(room.allowedActions).not.toContain('leasing.room.delete');
    expect(room.blockedActions).toEqual([]);
    expect(button('儲存')).toBeDefined();
    expect(button('刪除')).toBeUndefined();
    expect(root().textContent).not.toContain(reason);
  });

  it.each(['', '?property=' + managed])('links to create in an allowed scope %s', async (query) => {
    await harness.navigateByUrl('/workbench' + query);
    expect(field('a[pageActions]').getAttribute('href')).toBe('/workbench/rooms/new' + query);
  });

  it.each(['', '?property=' + managed])(
    'hides both create controls without an action in scope %s',
    async (query) => {
      canCreate = query !== '';
      if (query) properties[0].allowedActions = [];
      await harness.navigateByUrl('/workbench' + query);
      await stable();
      expect(field('nz-select').textContent).toContain(query ? '海景大樓' : '全部物業');
      expect(root().querySelector('a[pageActions]')).toBeNull();
      expect(root().querySelector('[aria-label="新增房間"]')).toBeNull();
    },
  );

  it('returns from deletion with property and view only', async () => {
    const query = scope + '&view=all';
    await harness.navigateByUrl(edit('203') + query + '&lease=' + id('204') + '&room=' + id('203'));
    await stable();
    await confirm('刪除', '203', '刪除後無法復原。');
    rooms = rooms.filter((room) => room.number !== '203');
    http
      .expectOne({ method: 'DELETE', url: roomsUrl + '/' + id('203') })
      .flush(null, { status: 204, statusText: 'No Content' });
    await vi.waitFor(() => expect(url()).toBe('/workbench' + query));
    await stable();
    expect(root().textContent).toContain('請從左側選擇房間');
  });
});
