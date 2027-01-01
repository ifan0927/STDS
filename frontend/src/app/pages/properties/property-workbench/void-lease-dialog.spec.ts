import { provideLocationMocks } from '@angular/common/testing';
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
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';
import { of } from 'rxjs';
import { collectionLease } from '../../../../../e2e/ui-shots/collection-data';
import { tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseDetails, Room } from '../../../api/generated/client/model';
import { CreateReminder } from '../../../core/create-reminder';
import { workbenchRoutes } from '../workbench.routes';
import { PropertyWorkbenchPage } from './property-workbench-page';

describe('LEASE-049 workbench lease actions', () => {
  let harness: RouterTestingHarness;
  let http: HttpTestingController;
  let lease: LeaseDetails;
  let vacant: boolean;
  let canCreate: boolean;
  let holdLease: boolean;
  let replacement: LeaseDetails | undefined;
  let failRefresh: boolean;
  let listReads: number;
  let roomReads: number;
  let leaseReads: number;
  const action = 'leasing.lease.void';
  const reason = '房號選錯';
  const blocked = '還有未作廢的租金收款';
  const root = () => harness.routeNativeElement!;
  const stable = () => harness.fixture.whenStable();
  const trigger = () => root().querySelector<HTMLButtonElement>('.ant-card-extra button')!;
  const dialog = () => document.querySelector('app-void-lease-dialog')!;
  const input = () => dialog().querySelector('input')!;
  const save = () =>
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
  const cancel = () =>
    document.querySelector<HTMLButtonElement>('.ant-modal-footer button')!.click();
  const post = () =>
    http.expectOne({ method: 'POST', url: '/api/v1/leases/' + lease.id + '/void' });
  const rowsPath = '/api/v1/workbench-rows';
  const backend: HttpInterceptorFn = (req, next) => {
    const reply = (body: unknown) => of(new HttpResponse({ body }));
    if (req.method === 'POST') return next(req);
    if (req.url === '/api/v1/me')
      return reply({
        allowedActions: [
          'leasing.room.list',
          'leasing.room.view',
          'leasing.lease.view',
          ...(canCreate ? ['leasing.lease.create'] : []),
        ],
      });
    if (req.url === rowsPath) {
      listReads++;
      if (failRefresh && !req.params.has('roomId')) return next(req);
      const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
      const row = json.items.find((item) => item.room.id === lease.room.id)!;
      if (vacant) delete row.lease;
      if (replacement)
        row.lease = { ...row.lease!, id: replacement.id, tenantName: replacement.tenant.name };
      return reply({ ...json, items: [row], total: 1 });
    }
    if (req.url === '/api/v1/leases/' + lease.id) {
      leaseReads++;
      if (holdLease) return next(req);
      return reply(structuredClone(lease));
    }
    if (replacement && req.url === '/api/v1/leases/' + replacement.id) {
      leaseReads++;
      return reply(replacement);
    }
    const replies: Record<string, unknown> = tabReplies;
    const { json } = replies['GET ' + req.url] as { json: Room };
    if (req.url === '/api/v1/rooms/' + lease.room.id) {
      roomReads++;
      return reply({
        ...json,
        voidedLeases: vacant
          ? [
              {
                tenantName: lease.tenant.name,
                startDate: lease.startDate,
                endDate: lease.endDate,
                voidedByName: '林雅琪',
                voidedAt: '2026-12-24T02:12:00Z',
                reason,
              },
            ]
          : [],
      });
    }
    return reply(json);
  };

  beforeEach(async () => {
    canCreate = true;
    holdLease = false;
    replacement = undefined;
    lease = collectionLease();
    lease.allowedActions = [action];
    vacant = failRefresh = false;
    listReads = roomReads = leaseReads = 0;
    TestBed.configureTestingModule({
      providers: [
        provideLocationMocks(),
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideNzIcons([PlusOutline]),
        provideHttpClient(withInterceptors([backend])),
        provideHttpClientTesting(),
      ],
    });
    harness = await RouterTestingHarness.create();
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  async function open() {
    const query = new URLSearchParams({ room: lease.room.id, tab: 'lease' });
    if (!vacant) query.set('lease', lease.id);
    await harness.navigateByUrl('/workbench?' + query, PropertyWorkbenchPage);
    await stable();
  }

  async function menu() {
    trigger().click();
    await vi.waitFor(() => expect(document.querySelector('[nz-menu-item]')).toBeTruthy());
    return Array.from(document.querySelectorAll<HTMLElement>('[nz-menu-item] :is(button,a)'));
  }

  async function edit() {
    await open();
    (await menu()).at(-1)!.click();
    await stable();
  }

  async function send() {
    await edit();
    input().value = reason;
    input().dispatchEvent(new Event('input'));
    save().click();
    const request = post();
    expect(request.request.body).toEqual({ reason });
    return request;
  }

  function reject(req: TestRequest, status = 500, title = '暫時無法處理', field?: string) {
    const code = 'leasing.lease_void_failed';
    req.flush(
      {
        type: 'about:blank',
        status,
        title,
        code,
        ...(field ? { errors: [{ field, code, message: title }] } : {}),
      },
      { status, statusText: 'Error', headers: { 'Content-Type': 'application/problem+json' } },
    );
  }

  it('orders creation before void and identifies the room and tenant', async () => {
    await open();
    expect(trigger().textContent.trim()).toBe('租約操作');
    const items = await menu();
    expect(items.map((item) => item.textContent.trim())).toEqual(['新增租約', '作廢租約']);
    expect(items[0].getAttribute('role')).toBe('menuitem');
    expect(items[0].closest('li')!.getAttribute('role')).toBe('none');
    items[1].click();
    await stable();
    expect(document.querySelector('.ant-modal-title')!.textContent.trim()).toBe(
      '作廢租約：A05 陳小華',
    );
    expect(dialog().textContent).toContain('租約與押金收款會一起作廢，房間恢復為空房，不能復原。');
    expect(save().textContent.trim()).toBe('作廢');
    expect(save().classList.contains('ant-btn-dangerous')).toBe(true);
  });

  it('omits the vacancy claim with another lease', async () => {
    lease.otherLeases = [
      {
        id: 'other',
        tenantName: '林小姐',
        startDate: '2027-02-01',
        endDate: '2028-01-31',
        status: 'upcoming',
      },
    ];
    await edit();
    expect(dialog().textContent).toContain('租約與押金收款會一起作廢，不能復原。');
    expect(dialog().textContent).not.toContain('空房');
  });

  it('keeps the direct creation link for a vacant room', async () => {
    vacant = true;
    await open();
    expect(trigger()).toBeNull();
    expect(root().querySelector('.ant-card-extra a')!.textContent.trim()).toBe('新增租約');
  });

  it('hides void when neither allowed nor blocked', async () => {
    lease.allowedActions = [];
    await open();
    expect((await menu()).map((item) => item.textContent.trim())).toEqual(['新增租約']);
    expect(root().textContent).not.toContain('已作廢的租約');
  });

  it('omits the header action when no lease operation is available', async () => {
    canCreate = false;
    lease.allowedActions = [];
    await open();
    expect(root().querySelector('.ant-card-extra')!.textContent).toContain('租約至');
    expect(root().querySelector('.ant-card-head :is(a,button)')).toBeNull();
  });

  it('disables the creation menu until the lease has loaded', async () => {
    holdLease = true;
    await open();
    expect(trigger().disabled).toBe(true);
    http.expectOne('/api/v1/leases/' + lease.id).flush(lease);
    await stable();
    expect(trigger().disabled).toBe(false);
  });

  it('returns focus to the lease trigger after cancelling the dialog', async () => {
    await edit();
    input().focus();
    expect(document.activeElement).toBe(input());
    cancel();
    await vi.waitFor(() => expect(dialog()).toBeNull());
    expect(document.activeElement).toBe(trigger());
  });

  it('keeps the disabled reason keyboard accessible without activating void', async () => {
    lease.allowedActions = [];
    lease.blockedActions = [{ action, reason: blocked }];
    await open();
    const item = (await menu())[1];
    expect(item.getAttribute('aria-disabled')).toBe('true');
    expect(item.tabIndex).toBe(0);
    item.focus();
    expect(document.activeElement?.textContent).toContain(blocked);
    item.click();
    item.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await stable();
    expect(dialog()).toBeNull();
  });

  it('locks the menu while collection is pending or unknown', async () => {
    await open();
    root().querySelector<HTMLButtonElement>('app-collection-panel button[type=submit]')!.click();
    await stable();
    expect(trigger().disabled).toBe(true);
    reject(http.expectOne('/api/v1/leases/' + lease.id + '/receipts'));
    await stable();
    expect(trigger().disabled).toBe(true);
  });

  it('stays on the room, removes the lease URL and shows the audit trail after void', async () => {
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const request = await send();
    vacant = true;
    request.flush({});
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已作廢租約'));
    await stable();
    expect(dialog()).toBeNull();
    expect(TestBed.inject(Router).url).toBe('/workbench?room=' + lease.room.id + '&tab=lease');
    expect(root().querySelector('[role=option][aria-selected=true]')!.textContent).not.toContain(
      '陳小華',
    );
    expect(root().querySelector('.ant-card-head-title')!.textContent.trim()).toBe('和安大樓 A05');
    const text = root().querySelector('nz-tabs')!.textContent.replace(/\s+/g, ' ');
    expect(text).toContain('此房間目前沒有租約');
    expect(text).toContain('已作廢的租約');
    expect(text).toContain('陳小華 2026-01-10 至 2027-01-09');
    expect(text).toContain('林雅琪 於 2026-12-24 10:12 作廢，原因：房號選錯');
    expect(roomReads).toBe(2);
    expect(leaseReads).toBe(1);
  });

  it('keeps the lease tab and shows the voided row after picking the only lease from the list', async () => {
    await harness.navigateByUrl('/workbench', PropertyWorkbenchPage);
    await stable();
    root().querySelector<HTMLElement>('[role=option]')!.click();
    await stable();
    const router = TestBed.inject(Router);
    expect(router.url).not.toContain('tab=');
    expect(router.url).toContain('lease=' + lease.id);
    (await menu()).at(-1)!.click();
    await stable();
    input().value = reason;
    input().dispatchEvent(new Event('input'));
    save().click();
    vacant = true;
    post().flush({});
    await vi.waitFor(() => expect(router.url).toContain('tab=lease'));
    await stable();
    expect(root().querySelector('[role=tab][aria-selected=true]')!.textContent.trim()).toBe('租約');
    const tab = root().querySelector('nz-tabs')!.textContent.replace(/\s+/g, ' ');
    expect(tab).toContain('已作廢的租約');
    expect(tab).toContain('陳小華 2026-01-10 至 2027-01-09');
    expect(tab).toContain('林雅琪 於 2026-12-24 10:12 作廢，原因：房號選錯');
    const create = root().querySelector('.ant-card-extra a');
    expect(create?.textContent.trim()).toBe('新增租約');
    expect(document.activeElement).toBe(create);
  });

  it('loads the remaining lease once when the selected lease is voided', async () => {
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const request = await send();
    replacement = {
      ...lease,
      id: '0193f0a0-0000-7000-8000-000000009999',
      tenant: { ...lease.tenant, name: '林小姐', phones: ['0911-111-111'] },
    };
    request.flush({});
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已作廢租約'));
    await stable();
    expect(root().querySelector('.ant-card-head-title')!.textContent.trim()).toBe(
      '和安大樓 A05 林小姐',
    );
    expect(root().querySelector('.ant-card-extra')!.textContent).toContain('0911-111-111');
    expect(leaseReads).toBe(2);
    expect(TestBed.inject(Router).url).not.toContain('lease=');
  });

  it('shows the reason error under the empty field', async () => {
    await edit();
    save().click();
    const request = post();
    expect(request.request.body).toEqual({ reason: '' });
    reject(request, 422, '請填寫作廢原因', 'reason');
    await stable();
    expect(dialog().querySelector('app-field-errors')!.textContent).toContain('請填寫作廢原因');
    expect(input().disabled).toBe(false);
    expect(roomReads).toBe(1);
  });

  it('keeps edits on refusal and reloads the workbench behind the dialog', async () => {
    const request = await send();
    lease.allowedActions = [];
    lease.blockedActions = [{ action, reason: blocked }];
    reject(request, 409, blocked);
    await stable();
    expect(dialog().textContent).toContain(blocked);
    expect(input().value).toBe(reason);
    expect(input().disabled).toBe(false);
    expect(listReads).toBeGreaterThan(1);
    expect(roomReads).toBe(2);
    expect(leaseReads).toBe(2);
  });

  it('retries the frozen reason with its original key and sets no login reminder', async () => {
    const remember = vi.spyOn(TestBed.inject(CreateReminder), 'remember');
    const request = await send();
    reject(request);
    await stable();
    expect(input().disabled).toBe(true);
    expect(dialog().textContent).toContain('請再按「作廢」重送');
    save().click();
    const retry = post();
    expect(retry.request.body).toEqual(request.request.body);
    const key = request.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
    reject(retry, 401);
    await stable();
    expect(remember).not.toHaveBeenCalled();
  });

  it.each(['saved', 'rejected', 'unknown'])('handles failed refresh after %s', async (state) => {
    const warning = vi.spyOn(TestBed.inject(NzMessageService), 'warning');
    const request = await send();
    failRefresh = true;
    if (state === 'saved') request.flush({});
    else if (state === 'rejected') reject(request, 409, blocked);
    else {
      reject(request);
      await stable();
      cancel();
    }
    await vi.waitFor(() => expect(roomReads).toBe(2));
    reject(http.expectOne((req) => req.url === rowsPath));
    await stable();
    if (state === 'rejected') {
      expect(warning).not.toHaveBeenCalled();
      expect(input().value).toBe(reason);
    } else {
      await vi.waitFor(() =>
        expect(warning).toHaveBeenCalledWith(
          state === 'saved' ? '已作廢，但畫面更新失敗，請重新整理' : '畫面更新失敗，請重新整理',
        ),
      );
    }
  });

  it('immediately reloads when a pending void is cancelled', async () => {
    const request = await send();
    vacant = true;
    cancel();
    expect(request.cancelled).toBe(true);
    expect(roomReads).toBe(2);
    await stable();
    expect(root().textContent).toContain('已作廢的租約');
    expect(TestBed.inject(Router).url).not.toContain('lease=');
  });
});
