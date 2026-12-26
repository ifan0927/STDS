import { Location } from '@angular/common';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideLocationMocks } from '@angular/common/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';
import { firstValueFrom } from 'rxjs';

import type { Me, User, UserAction } from '../../../api/generated/client/model';
import {
  listUsersQueryPageMax,
  listUsersQueryQMax,
} from '../../../api/generated/zod/platform/platform.zod';
import { CurrentUser } from '../../../core/current-user';
import { UserListPage } from './user-list-page';

@Component({ template: '' })
class Elsewhere {}

const admin: Me = {
  userId: 'u0',
  email: 'boss@example.com',
  displayName: 'Boss',
  roles: ['admin'],
  allowedActions: ['platform.user.list', 'platform.user.create'],
};

function person(name: string, allowedActions: UserAction[]): User {
  return {
    id: `id-${name}`,
    email: `${name.toLowerCase()}@example.com`,
    displayName: name,
    status: 'active',
    roles: ['admin', 'leasing_staff'],
    createdAt: '2026-12-18T03:35:00Z',
    allowedActions,
    emailEditable: false,
  };
}

const problem403 = {
  status: 403,
  statusText: 'Forbidden',
  headers: { 'Content-Type': 'application/problem+json' },
};

describe('UserListPage', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [
            { path: 'users', component: UserListPage },
            { path: '**', component: Elsewhere },
          ],
          withComponentInputBinding(),
        ),
        provideHttpClient(),
        provideHttpClientTesting(),
        // A browser history that tests can go Back in.
        provideLocationMocks(),
        provideNzIcons([PlusOutline]),
      ],
    });
    http = TestBed.inject(HttpTestingController);
  });

  // Logs `me` in, opens `url`, and answers the role names.
  async function open(url: string, me: Me = admin): Promise<void> {
    const loaded = firstValueFrom(TestBed.inject(CurrentUser).load());
    http.expectOne('/api/v1/me').flush(me);
    await loaded;
    harness = await RouterTestingHarness.create();
    await harness.navigateByUrl(url);
    http.expectOne('/api/v1/roles').flush({
      items: [
        { code: 'admin', name: '管理員' },
        { code: 'leasing_staff', name: '租賃人員' },
      ],
    });
  }

  // Answers the next GET /users with `users` and returns its query parameters.
  // A click starts a navigation, then the request, so this waits for it.
  async function answerList(
    users: User[] = [],
    total = users.length,
  ): Promise<Record<string, string | null>> {
    const request = await vi.waitFor(() => http.expectOne((r) => r.url === '/api/v1/users'));
    request.flush({ items: users, page: 1, pageSize: 20, total });
    await harness.fixture.whenStable();
    const params = request.request.params;
    return Object.fromEntries(params.keys().map((key) => [key, params.get(key)]));
  }

  function page(): HTMLElement {
    return harness.routeNativeElement as HTMLElement;
  }

  function searchBox(): HTMLInputElement {
    return page().querySelector<HTMLInputElement>('input[aria-label="搜尋名稱或 Email"]')!;
  }

  function buttonsIn(row: Element): string[] {
    return [...row.querySelectorAll('td:last-child a, td:last-child button')].map(
      (b) => b.textContent?.trim() ?? '',
    );
  }

  function clickText(root: ParentNode, selector: string, text: string): void {
    const element = [...root.querySelectorAll<HTMLElement>(selector)].find(
      (e) => e.textContent?.trim() === text,
    );
    if (!element) throw new Error(`no ${selector} with text ${text}`);
    element.click();
  }

  // The confirmation dialog, once it is open; it renders outside the page.
  async function confirmDialog(): Promise<Element> {
    return vi.waitFor(() => {
      const dialog = document.querySelector('.ant-modal-confirm');
      if (!dialog) throw new Error('no confirmation dialog');
      return dialog;
    });
  }

  afterEach(() => http.verify());

  it('requests the page, sort, search, and status in the URL', async () => {
    await open('/users?page=2&pageSize=50&sort=-createdAt&q=amy&status=active');
    expect(await answerList()).toEqual({
      page: '2',
      pageSize: '50',
      sort: '-createdAt',
      q: 'amy',
      status: 'active',
    });
  });

  it('requests the contract defaults when the URL has none', async () => {
    await open('/users');
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
  });

  it('falls back to the defaults for values the contract does not allow', async () => {
    await open('/users?page=0&pageSize=500&sort=password&status=deleted');
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
  });

  it('falls back to the first page beyond the last page the contract allows', async () => {
    await open(`/users?page=${listUsersQueryPageMax + 1}`);
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
  });

  it('keeps the last page the contract allows', async () => {
    await open(`/users?page=${listUsersQueryPageMax}`);
    expect(await answerList()).toMatchObject({ page: String(listUsersQueryPageMax) });
  });

  it('drops a search longer than the contract allows', async () => {
    await open(`/users?q=${'a'.repeat(listUsersQueryQMax + 1)}&status=active`);
    expect(await answerList()).toEqual({
      page: '1',
      pageSize: '20',
      sort: 'email',
      status: 'active',
    });
    expect(searchBox().value).toBe('');
  });

  it('keeps a search of the longest length the contract allows', async () => {
    const q = 'a'.repeat(listUsersQueryQMax);
    await open(`/users?q=${q}`);
    expect(await answerList()).toMatchObject({ q });
  });

  it('drops a search given more than once', async () => {
    // As an array, `q` would pass the length check and go out twice.
    await open(`/users?q=a&q=${'b'.repeat(listUsersQueryQMax)}`);
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
    expect(searchBox().value).toBe('');
  });

  it('falls back to the defaults for the other parameters given more than once', async () => {
    await open(
      '/users?page=2&page=2&pageSize=50&pageSize=50&sort=-email&sort=-email&status=active&status=active',
    );
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
  });

  it('puts a search in the URL and starts again from page 1', async () => {
    await open('/users?page=3');
    await answerList();
    searchBox().value = ' bob ';
    clickText(page(), 'button', '搜尋');
    expect(await answerList()).toMatchObject({ page: '1', q: 'bob' });
    expect(TestBed.inject(Router).url).toBe('/users?q=bob');
  });

  it('clears search, status, pagination and sort and returns to /users', async () => {
    await open('/users?page=2&pageSize=50&sort=-createdAt&q=amy&status=active');
    await answerList([], 80);
    expect(searchBox().value).toBe('amy');
    searchBox().value = 'bob';
    clickText(page(), 'button', '清除');
    expect(await answerList()).toEqual({ page: '1', pageSize: '20', sort: 'email' });
    expect(TestBed.inject(Router).url).toBe('/users');
    expect(searchBox().value).toBe('');
  });

  it('puts the status filter in the URL', async () => {
    await open('/users');
    await answerList();
    const filter = page().querySelector('nz-segmented');
    expect(filter?.getAttribute('aria-label')).toBe('狀態');
    expect(filter?.getAttribute('role')).toBe('radiogroup');
    clickText(page(), 'nz-segmented label', '已停用');
    expect(await answerList()).toMatchObject({ status: 'inactive' });
    expect(TestBed.inject(Router).url).toBe('/users?status=inactive');
  });

  it('puts the sort in the URL when a column header is clicked', async () => {
    await open('/users');
    await answerList([person('Amy', [])]);
    clickText(page(), 'th', '建立時間');
    expect(await answerList([person('Amy', [])])).toMatchObject({ sort: 'createdAt' });
    expect(TestBed.inject(Router).url).toBe('/users?sort=createdAt');

    clickText(page(), 'th', '建立時間');
    expect(await answerList()).toMatchObject({ sort: '-createdAt' });
    expect(TestBed.inject(Router).url).toBe('/users?sort=-createdAt');
  });

  it('puts the page in the URL', async () => {
    await open('/users?q=a');
    await answerList([person('Amy', [])], 45);
    page().querySelector<HTMLElement>('nz-pagination li[title="2"]')!.click();
    expect(await answerList()).toMatchObject({ page: '2', q: 'a' });
    expect(TestBed.inject(Router).url).toBe('/users?page=2&q=a');
  });

  it('shows on each row exactly the buttons its allowedActions allow', async () => {
    await open('/users');
    await answerList([
      person('Amy', []),
      person('Bob', ['platform.user.update']),
      person('Cat', [
        'platform.user.update',
        'platform.user.assign_roles',
        'platform.user.deactivate',
      ]),
    ]);
    const rows = page().querySelectorAll('tbody tr');
    expect([...rows].map(buttonsIn)).toEqual([[], ['編輯'], ['編輯', '角色', '停用']]);
  });

  it('shows the people with role names and the creation time in Taiwan time', async () => {
    await open('/users');
    await answerList([person('Amy', [])]);
    const cells = [...page().querySelectorAll('tbody td')].map((td) => td.textContent?.trim());
    expect(cells.slice(0, 5)).toEqual([
      'Amy',
      'amy@example.com',
      '有效',
      '管理員、租賃人員',
      '2026-12-18 11:35',
    ]);
  });

  it('shows 新增人員 only when the backend allows creating people', async () => {
    await open('/users', { ...admin, allowedActions: ['platform.user.list'] });
    await answerList();
    expect(page().textContent).not.toContain('新增人員');
  });

  it('shows 新增人員 when the backend allows creating people', async () => {
    await open('/users');
    await answerList();
    expect(page().textContent).toContain('新增人員');
  });

  it('says so when no one matches', async () => {
    await open('/users?q=nobody');
    await answerList([]);
    expect(page().textContent).toContain('沒有符合條件的人員');
  });

  it('moves to the new last page when the last person on a page is deactivated', async () => {
    await open('/users');
    await answerList([person('Amy', [])], 21);
    await harness.navigateByUrl('/users?page=2&status=active');
    await answerList([person('Bob', ['platform.user.deactivate'])], 21);

    clickText(page(), 'tbody button', '停用');
    clickText(await confirmDialog(), 'button', '停用');
    http.expectOne('/api/v1/users/id-Bob/deactivate').flush(person('Bob', []));
    // Page 2 is now past the end: 20 people fit on page 1. (Not answerList:
    // its whenStable would wait for the request the correction starts.)
    const reload = await vi.waitFor(() => http.expectOne((r) => r.url === '/api/v1/users'));
    expect(reload.request.params.get('page')).toBe('2');
    reload.flush({ items: [], page: 2, pageSize: 20, total: 20 });
    expect(await answerList([person('Amy', [])], 20)).toMatchObject({
      page: '1',
      status: 'active',
    });
    expect(TestBed.inject(Router).url).toBe('/users?status=active');
    expect(page().textContent).not.toContain('沒有符合條件的人員');

    // The empty page was replaced in the history: Back goes to the list before it.
    const location = TestBed.inject(Location);
    location.back();
    expect(location.path()).toBe('/users');
  });

  it('stays on a page past the end when no one matches at all', async () => {
    await open('/users?page=2&q=nobody');
    await answerList([], 0);
    expect(page().textContent).toContain('沒有符合條件的人員');
    expect(TestBed.inject(Router).url).toBe('/users?page=2&q=nobody');
  });

  it('shows the no-permission result on 403', async () => {
    await open('/users');
    http
      .expectOne((r) => r.url === '/api/v1/users')
      .flush(
        { type: 'about:blank', title: '沒有權限', status: 403, code: 'platform.forbidden' },
        problem403,
      );
    await harness.fixture.whenStable();
    expect(page().textContent).toContain('您沒有檢視此頁的權限');
    expect(page().querySelector('nz-table')).toBeNull();
  });

  it('shows the Problem title when loading fails', async () => {
    await open('/users');
    http
      .expectOne((r) => r.url === '/api/v1/users')
      .flush(
        { type: 'about:blank', title: '系統忙碌中', status: 503, code: 'platform.unavailable' },
        { ...problem403, status: 503, statusText: 'Unavailable' },
      );
    await harness.fixture.whenStable();
    expect(page().querySelector('nz-alert')?.textContent).toContain('系統忙碌中');
  });

  it('keeps the search and filter when loading fails, so the conditions can change', async () => {
    await open('/users?q=amy');
    http
      .expectOne((r) => r.url === '/api/v1/users')
      .flush(
        { type: 'about:blank', title: '系統忙碌中', status: 503, code: 'platform.unavailable' },
        { ...problem403, status: 503, statusText: 'Unavailable' },
      );
    await harness.fixture.whenStable();
    expect(page().querySelector('nz-segmented')).not.toBeNull();
    searchBox().value = 'bob';
    clickText(page(), 'button', '搜尋');
    expect(await answerList([person('Bob', [])])).toMatchObject({ q: 'bob' });
    expect(page().querySelector('nz-alert')).toBeNull();
    expect(page().textContent).toContain('bob@example.com');
  });

  it('deactivates only after the person confirms, then reloads the page', async () => {
    await open('/users?page=2');
    await answerList([person('Bob', ['platform.user.deactivate'])], 21);

    const trigger = page().querySelector('tbody button')!;
    expect(trigger.textContent.trim()).toBe('停用');
    expect(trigger.classList).toContain('ant-btn-dangerous');
    clickText(page(), 'tbody button', '停用');
    const dialog = await confirmDialog();
    const ok = dialog.querySelector('button.ant-btn-primary')!;
    expect(ok.textContent.trim()).toBe('停用');
    expect(ok.classList).toContain('ant-btn-dangerous');
    expect(dialog.textContent).toContain('確定要停用 Bob 嗎？');
    expect(dialog.textContent).toContain('停用後此人會立即被登出。');
    http.expectNone('/api/v1/users/id-Bob/deactivate');

    clickText(dialog, 'button', '停用');
    const deactivate = http.expectOne('/api/v1/users/id-Bob/deactivate');
    expect(deactivate.request.method).toBe('POST');
    deactivate.flush({ ...person('Bob', []), status: 'inactive' });
    expect(await answerList()).toMatchObject({ page: '2' });
  });

  it('does not deactivate when the person cancels', async () => {
    await open('/users');
    await answerList([person('Bob', ['platform.user.deactivate'])]);
    clickText(page(), 'tbody button', '停用');
    clickText(await confirmDialog(), 'button', '取消');
    await vi.waitFor(() => expect(document.querySelector('.ant-modal-confirm')).toBeNull());
    http.expectNone('/api/v1/users/id-Bob/deactivate');
  });

  // The roles dialog, once its boxes have loaded; it renders outside the page.
  // It loads the person afresh: `loaded` is how the backend has them now.
  async function rolesDialog(loaded: User): Promise<Element> {
    const fresh = await vi.waitFor(() => http.expectOne(`/api/v1/users/${loaded.id}`));
    expect(fresh.request.method).toBe('GET');
    fresh.flush(loaded);
    const roles = await vi.waitFor(() => http.expectOne('/api/v1/roles'));
    roles.flush({
      items: [
        { code: 'admin', name: '管理員' },
        { code: 'leasing_staff', name: '租賃人員' },
      ],
    });
    return vi.waitFor(() => {
      const dialog = document.querySelector('.ant-modal');
      if (!dialog?.querySelector('input[type="checkbox"]')) throw new Error('no roles dialog');
      return dialog;
    });
  }

  it('assigns roles in a dialog from the row, then says 已儲存 and reloads in place', async () => {
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    await open('/users?page=2&q=a&sort=-createdAt');
    await answerList(
      [
        person('Amy', ['platform.user.assign_roles']),
        person('Bob', ['platform.user.assign_roles']),
      ],
      45,
    );

    const bobRow = [...page().querySelectorAll('tbody tr')].find((r) =>
      r.textContent?.includes('bob@example.com'),
    )!;
    clickText(bobRow, 'button', '角色');
    const dialog = await rolesDialog(person('Bob', ['platform.user.assign_roles']));
    expect(dialog.querySelector('.ant-modal-title')?.textContent?.trim()).toBe('指派角色：Bob');
    clickText(dialog, 'label', '管理員');
    clickText(dialog, 'button', '儲存');
    const assign = http.expectOne('/api/v1/users/id-Bob/roles');
    expect(assign.request.method).toBe('PUT');
    expect(assign.request.body).toEqual({ roles: ['leasing_staff'] });
    expect(success).not.toHaveBeenCalled();
    assign.flush({ ...person('Bob', ['platform.user.assign_roles']), roles: ['leasing_staff'] });

    // The same page of the same list, without navigating.
    expect(await answerList([person('Bob', [])], 45)).toEqual({
      page: '2',
      pageSize: '20',
      sort: '-createdAt',
      q: 'a',
    });
    expect(success).toHaveBeenCalledWith('已儲存');
    expect(TestBed.inject(Router).url).toBe('/users?page=2&q=a&sort=-createdAt');
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
  });

  it('checks the roles a person has now in the dialog, not those of the row', async () => {
    await open('/users');
    // The row says admin and leasing_staff, and that roles may be assigned.
    await answerList([person('Bob', ['platform.user.assign_roles'])]);
    clickText(page(), 'tbody button', '角色');
    // Since the list loaded, another administrator left Bob only leasing_staff.
    const dialog = await rolesDialog({
      ...person('Bob', ['platform.user.assign_roles']),
      roles: ['leasing_staff'],
    });
    const box = (name: string) =>
      [...dialog.querySelectorAll('label')]
        .find((l) => l.textContent?.trim() === name)!
        .querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(box('管理員').checked).toBe(false);
    expect(box('租賃人員').checked).toBe(true);
    // Saving unchanged sends what the person has now, not the row's admin role.
    clickText(dialog, 'button', '儲存');
    const assign = http.expectOne('/api/v1/users/id-Bob/roles');
    expect(assign.request.body).toEqual({ roles: ['leasing_staff'] });
    assign.flush({ ...person('Bob', []), roles: ['leasing_staff'] });
    await answerList([person('Bob', [])]);
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
  });

  it('offers only 關閉 in the dialog when the person may no longer get roles', async () => {
    await open('/users');
    await answerList([person('Bob', ['platform.user.assign_roles'])]);
    clickText(page(), 'tbody button', '角色');
    const dialog = await rolesDialog(person('Bob', []));
    const footer = () =>
      [...dialog.querySelectorAll('.ant-modal-footer button')].map((b) => b.textContent?.trim());
    await vi.waitFor(() => expect(footer()).toEqual(['關閉']));
    clickText(dialog, 'button', '關閉');
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
    http.expectNone((r) => r.url === '/api/v1/users');
  });

  it('neither reloads nor says anything when the roles dialog closes without a save', async () => {
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    await open('/users');
    await answerList([person('Bob', ['platform.user.assign_roles'])]);
    clickText(page(), 'tbody button', '角色');
    clickText(await rolesDialog(person('Bob', ['platform.user.assign_roles'])), 'button', '取消');
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
    // afterEach's verify fails on a GET /users the test did not answer.
    http.expectNone((r) => r.url === '/api/v1/users');
    expect(success).not.toHaveBeenCalled();
  });
});
