import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { firstValueFrom } from 'rxjs';

import type { Me, User } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { UserFormPage } from './user-form-page';

@Component({ template: '' })
class Elsewhere {}

// Person ids are UUIDs, as the contract declares; the page sends no other.
const amyId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0001';
const bobId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0002';
const goneId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0003';

const admin: Me = {
  userId: 'u0',
  email: 'boss@example.com',
  displayName: 'Boss',
  roles: ['admin'],
  allowedActions: ['platform.user.list', 'platform.user.create'],
};

const amy: User = {
  id: amyId,
  email: 'amy@example.com',
  displayName: 'Amy',
  status: 'active',
  roles: [],
  createdAt: '2026-12-18T03:35:00Z',
  allowedActions: ['platform.user.update'],
  emailEditable: false,
};

const problemHeaders = { 'Content-Type': 'application/problem+json' };

describe('UserFormPage', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [
            { path: 'users/new', component: UserFormPage },
            { path: 'users/:id/edit', component: UserFormPage },
            { path: '**', component: Elsewhere },
          ],
          withComponentInputBinding(),
        ),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    const loaded = firstValueFrom(TestBed.inject(CurrentUser).load());
    http.expectOne('/api/v1/me').flush(admin);
    await loaded;
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());
  // A retry 401 survives a full page load in the same tab. Isolate each case.
  afterEach(() => sessionStorage.removeItem('stds.unconfirmed.' + admin.userId));

  // Opens /users/:id/edit and answers GET /users/:id with `person`.
  async function edit(person: User): Promise<void> {
    await harness.navigateByUrl(`/users/${person.id}/edit`);
    http.expectOne(`/api/v1/users/${person.id}`).flush(person);
    await harness.fixture.whenStable();
  }

  function page(): HTMLElement {
    return harness.routeNativeElement as HTMLElement;
  }

  function field(label: string): HTMLInputElement {
    const labelElement = [...page().querySelectorAll('label')].find(
      (l) => l.textContent?.trim() === label,
    );
    return page().querySelector<HTMLInputElement>(`#${labelElement?.htmlFor}`)!;
  }

  // The form item (label, input, and error message) around a field.
  function formItem(label: string): HTMLElement {
    return field(label).closest<HTMLElement>('nz-form-item')!;
  }

  // Types as a person would: a disabled field takes no input.
  function type(label: string, value: string): void {
    const input = field(label);
    if (input.disabled) {
      return;
    }
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  function saveButton(): HTMLButtonElement | undefined {
    return [...page().querySelectorAll('button')].find((b) => b.textContent?.trim() === '儲存');
  }

  function resendButton(): HTMLButtonElement | undefined {
    return [...page().querySelectorAll('button')].find((b) => b.textContent?.trim() === '重新送出');
  }

  // Presses 重新送出 and returns the request it sends.
  function resend(): TestRequest {
    resendButton()!.click();
    return http.expectOne('/api/v1/users');
  }

  // Presses 儲存 and returns the request it sends to `url`.
  function save(url: string): TestRequest {
    saveButton()!.click();
    return http.expectOne(url);
  }

  it.each(['email', 'displayName'])('marks %s as required on creation', async (id) => {
    await harness.navigateByUrl('/users/new');
    await harness.fixture.whenStable();
    expect(page().querySelector(`label[for="${id}"].ant-form-item-required`)).not.toBeNull();
  });

  it('keeps the required mark on locked Email', async () => {
    await edit(amy);
    expect(field('Email').disabled).toBe(true);
    expect(page().querySelector('label[for="email"].ant-form-item-required')).not.toBeNull();
  });

  it('shows required hints only on save and focuses the first missing field', async () => {
    await harness.navigateByUrl('/users/new');
    field('Email').focus();
    field('Email').blur();
    await harness.fixture.whenStable();
    expect(formItem('Email').textContent).not.toContain('請填寫');
    saveButton()!.click();
    await harness.fixture.whenStable();
    http.expectNone('/api/v1/users');
    expect(saveButton()!.disabled).toBe(false);
    expect(document.activeElement).toBe(field('Email'));
    expect(formItem('Email').textContent).toContain('請填寫Email');
    expect(formItem('顯示名稱').textContent).toContain('請填寫顯示名稱');
    type('Email', 'cat@example.com');
    await harness.fixture.whenStable();
    expect(formItem('Email').textContent).not.toContain('請填寫');
    saveButton()!.click();
    expect(document.activeElement).toBe(field('顯示名稱'));
  });

  it('shows the email limit on blur and clears it on edit', async () => {
    await harness.navigateByUrl('/users/new');
    field('Email').focus();
    type('Email', 'x'.repeat(255));
    await harness.fixture.whenStable();
    expect(formItem('Email').textContent).not.toContain('Email最多');
    field('Email').blur();
    await harness.fixture.whenStable();
    expect(formItem('Email').textContent).toContain('Email最多 254 字');
    type('Email', 'cat@example.com');
    await harness.fixture.whenStable();
    expect(formItem('Email').textContent).not.toContain('Email最多');
  });

  it('blocks an untouched long name but sends a locked overlong email', async () => {
    const email = 'x'.repeat(255);
    await edit({ ...amy, email, displayName: '名'.repeat(101) });
    saveButton()!.click();
    await harness.fixture.whenStable();
    http.expectNone(`/api/v1/users/${amyId}`);
    expect(document.activeElement).toBe(field('顯示名稱'));
    expect(formItem('顯示名稱').textContent).toContain('顯示名稱最多 100 字');
    type('顯示名稱', 'Amy');
    const request = save(`/api/v1/users/${amyId}`);
    await harness.fixture.whenStable();
    expect(saveButton()!.disabled).toBe(true);
    expect(request.request.body).toEqual({ email, displayName: 'Amy' });
    request.flush(amy);
  });

  describe('new person', () => {
    beforeEach(async () => {
      await harness.navigateByUrl('/users/new?page=2');
      type('Email', 'cat@example.com');
      type('顯示名稱', 'Cat');
    });

    it('sends the same Idempotency-Key again after a network failure', async () => {
      const first = save('/api/v1/users');
      expect(first.request.method).toBe('POST');
      expect(first.request.body).toEqual({ email: 'cat@example.com', displayName: 'Cat' });
      const key = first.request.headers.get('Idempotency-Key');
      expect(key).toBeTruthy();
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      expect(page().textContent).toContain('無法連線到伺服器');
      // The person may already exist: nothing can change until that is resolved.
      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('Email').disabled).toBe(true);
      expect(field('顯示名稱').disabled).toBe(true);
      expect(saveButton()).toBeUndefined();

      const retry = resend();
      expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
      expect(retry.request.body).toEqual(first.request.body);
      retry.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
      await harness.fixture.whenStable();
      // Back to the list it came from.
      expect(TestBed.inject(Router).url).toBe('/users?page=2');

      // The next person is a new request with a new key.
      await harness.navigateByUrl('/users/new');
      type('Email', 'dan@example.com');
      type('顯示名稱', 'Dan');
      const next = save('/api/v1/users');
      expect(next.request.headers.get('Idempotency-Key')).not.toBe(key);
      next.flush({ ...amy, id: 'id-dan' }, { status: 201, statusText: 'Created' });
    });

    it('lets the person correct the form when the resend is refused, with a new key', async () => {
      const first = save('/api/v1/users');
      const key = first.request.headers.get('Idempotency-Key');
      expect(key).toBeTruthy();
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      expect(field('Email').disabled).toBe(true);

      const retry = resend();
      expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
      retry.flush(
        {
          type: 'about:blank',
          title: 'email 已被使用',
          status: 409,
          code: 'platform.user_email_taken',
          operationRefused: true,
          errors: [
            { field: 'email', code: 'platform.user_email_taken', message: 'email 已被使用' },
          ],
        },
        { status: 409, statusText: 'Conflict', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().textContent).not.toContain('無法確認是否已新增');
      expect(resendButton()).toBeUndefined();
      expect(field('Email').disabled).toBe(false);
      expect(formItem('Email').textContent).toContain('email 已被使用');

      type('Email', 'cat2@example.com');
      const next = save('/api/v1/users');
      expect(next.request.headers.get('Idempotency-Key')).toBeTruthy();
      expect(next.request.body).toEqual({ email: 'cat2@example.com', displayName: 'Cat' });
      expect(next.request.headers.get('Idempotency-Key')).not.toBe(key);
      next.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('stays read-only when a proxy answers the resend with a code createUser never sends', async () => {
      const first = save('/api/v1/users');
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();

      // A Problem, but not from createUser: the backend may not have seen it.
      resend().flush(
        { type: 'about:blank', title: 'Conflict', status: 409, code: 'gateway.conflict' },
        { status: 409, statusText: 'Conflict', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('Email').disabled).toBe(true);
      expect(saveButton()).toBeUndefined();

      const again = resend();
      expect(again.request.headers.get('Idempotency-Key')).toBe(
        first.request.headers.get('Idempotency-Key'),
      );
      expect(again.request.body).toEqual(first.request.body);
      again.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('stays read-only while the first attempt is still in progress', async () => {
      const first = save('/api/v1/users');
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();

      resend().flush(
        {
          type: 'about:blank',
          title: '相同的請求正在處理中，請稍後再試',
          status: 409,
          code: 'platform.idempotency_in_progress',
        },
        { status: 409, statusText: 'Conflict', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().textContent).toContain('相同的請求正在處理中');
      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('Email').disabled).toBe(true);
      expect(saveButton()).toBeUndefined();

      const again = resend();
      expect(again.request.headers.get('Idempotency-Key')).toBe(
        first.request.headers.get('Idempotency-Key'),
      );
      again.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('locks the form while the request is in flight, so it shows what a resend sends', async () => {
      const first = save('/api/v1/users');
      await harness.fixture.whenStable();
      // A change typed now would not be in the request, nor in a resend.
      expect(field('Email').disabled).toBe(true);
      expect(field('顯示名稱').disabled).toBe(true);
      expect(saveButton()!.disabled).toBe(true);

      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      resendButton()!.click();
      const retry = http.expectOne('/api/v1/users');
      expect(retry.request.body).toEqual({
        email: field('Email').value,
        displayName: field('顯示名稱').value,
      });
      await harness.fixture.whenStable();
      expect(resendButton()!.disabled).toBe(true);
      retry.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    // No change detection runs between the actions below: the page must
    // lock itself when it sends, not when it next renders.
    it('locks the fields the moment it sends, so the form keeps what was sent', async () => {
      saveButton()!.click();
      const first = http.expectOne('/api/v1/users');
      expect(field('顯示名稱').disabled).toBe(true);
      type('顯示名稱', 'Dan');
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();

      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('顯示名稱').value).toBe('Cat');
      const retry = resend();
      expect(retry.request.body).toEqual({ email: 'cat@example.com', displayName: 'Cat' });
      retry.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('sends once when 儲存 is pressed twice before the page renders', () => {
      saveButton()!.click();
      saveButton()!.click();
      // expectOne fails if there were two requests (and two keys).
      http
        .expectOne('/api/v1/users')
        .flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('resends once when 重新送出 is pressed twice before the page renders', async () => {
      save('/api/v1/users').error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      resendButton()!.click();
      resendButton()!.click();
      http
        .expectOne('/api/v1/users')
        .flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    it('sends nothing when the form is submitted while the outcome is unknown', async () => {
      save('/api/v1/users').error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      page().querySelector('form')!.dispatchEvent(new Event('submit'));
      http.expectNone('/api/v1/users');
      expect(page().textContent).toContain('無法確認是否已新增');
    });

    it('stays read-only when the resend is refused for lack of permission', async () => {
      const first = save('/api/v1/users');
      first.error(new ProgressEvent('error'));
      await harness.fixture.whenStable();

      // Permission is checked before the key (ADR 0010): the first attempt
      // may still have created the person.
      resend().flush(
        { type: 'about:blank', title: '沒有權限', status: 403, code: 'platform.forbidden' },
        { status: 403, statusText: 'Forbidden', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().textContent).toContain(
        '目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。',
      );
      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('Email').disabled).toBe(true);
      expect(saveButton()).toBeUndefined();

      const again = resend();
      expect(again.request.headers.get('Idempotency-Key')).toBe(
        first.request.headers.get('Idempotency-Key'),
      );
      again.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
    });

    // One event, one alert (feedback.md): the reason goes into the warning.
    it('shows the reason inside the warning, and the form error once the outcome is known', async () => {
      save('/api/v1/users').error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      expect(page().querySelectorAll('nz-alert').length).toBe(1);
      expect(page().querySelector('.ant-alert-error')).toBeNull();
      expect(
        page().querySelector('.ant-alert-warning .ant-alert-description')?.textContent,
      ).toContain('無法連線到伺服器，請確認網路後再試一次。');

      resend().flush(
        {
          type: 'about:blank',
          title: '這個 email 已經有人使用。',
          status: 409,
          code: 'platform.user_email_taken',
          operationRefused: true,
        },
        { status: 409, statusText: 'Conflict', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().querySelector('.ant-alert-warning')).toBeNull();
      expect(page().querySelector('.ant-alert-error')?.textContent).toContain(
        '這個 email 已經有人使用。',
      );
    });

    it('says inside the warning why a 403 to 重新送出 settles nothing', async () => {
      save('/api/v1/users').error(new ProgressEvent('error'));
      await harness.fixture.whenStable();
      resend().flush(
        { type: 'about:blank', title: '沒有權限', status: 403, code: 'platform.forbidden' },
        { status: 403, statusText: 'Forbidden', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().querySelector('.ant-alert-error')).toBeNull();
      expect(
        page().querySelector('.ant-alert-warning .ant-alert-description')?.textContent,
      ).toContain('目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。');
    });

    it('stays read-only when the resend gets a 401', async () => {
      save('/api/v1/users').error(new ProgressEvent('error'));
      await harness.fixture.whenStable();

      // In the app the interceptor loads /login as well; this page has none.
      resend().flush(
        { type: 'about:blank', title: '請先登入', status: 401, code: 'platform.unauthenticated' },
        { status: 401, statusText: 'Unauthorized', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(page().textContent).toContain('無法確認是否已新增');
      expect(field('Email').disabled).toBe(true);
      expect(saveButton()).toBeUndefined();
    });

    it('lets the person correct the form after a 403 to the first attempt', async () => {
      save('/api/v1/users').flush(
        { type: 'about:blank', title: '沒有權限', status: 403, code: 'platform.forbidden' },
        { status: 403, statusText: 'Forbidden', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      // A new key was refused: no earlier attempt exists, so nothing was saved.
      expect(page().textContent).toContain('沒有權限');
      expect(page().textContent).not.toContain('無法確認');
      expect(field('Email').disabled).toBe(false);
      expect(saveButton()).toBeDefined();
    });

    it('treats a 5xx as unknown and offers the list to check', async () => {
      save('/api/v1/users').flush('<html>Bad Gateway</html>', {
        status: 502,
        statusText: 'Bad Gateway',
      });
      await harness.fixture.whenStable();
      expect(field('Email').disabled).toBe(true);
      const back = [...page().querySelectorAll('a')].find(
        (a) => a.textContent?.trim() === '回到清單確認',
      );
      back!.click();
      await harness.fixture.whenStable();
      expect(TestBed.inject(Router).url).toBe('/users?page=2');
    });

    it('shows each field error next to its field and the title above the form', async () => {
      save('/api/v1/users').flush(
        {
          type: 'about:blank',
          title: '資料有誤',
          status: 422,
          code: 'platform.invalid_input',
          errors: [{ field: 'email', code: 'platform.email_taken', message: 'email 已被使用' }],
        },
        { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(formItem('Email').textContent).toContain('email 已被使用');
      expect(formItem('顯示名稱').textContent).not.toContain('email 已被使用');
      expect(page().querySelector('nz-alert')?.textContent).toContain('資料有誤');
    });

    it('shows every error on the same field, and one for no field above the form', async () => {
      save('/api/v1/users').flush(
        {
          type: 'about:blank',
          title: '資料有誤',
          status: 422,
          code: 'platform.invalid_input',
          errors: [
            { field: 'email', code: 'platform.email_invalid', message: 'email 格式不正確' },
            { field: 'roles', code: 'platform.role_unknown', message: '角色不存在' },
            { field: 'email', code: 'platform.email_domain', message: 'email 網域不允許' },
          ],
        },
        { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(formItem('Email').textContent).toContain('email 格式不正確');
      expect(formItem('Email').textContent).toContain('email 網域不允許');
      const alerts = [...page().querySelectorAll('nz-alert')].map((a) => a.textContent);
      expect(alerts).toEqual([
        expect.stringContaining('資料有誤'),
        expect.stringContaining('角色不存在'),
      ]);
    });
  });

  it.each([
    ['an ?id= query parameter', `/users/new?id=${amyId}`],
    ['an ;id= matrix parameter', `/users/new;id=${amyId}`],
  ])('stays a create page when the address has %s', async (_, url) => {
    await harness.navigateByUrl(url);
    // An `id` taken from elsewhere would load that person and save with PUT.
    http.expectNone(`/api/v1/users/${amyId}`);
    expect(page().querySelector('h1')?.textContent).toBe('新增人員');
    type('Email', 'cat@example.com');
    type('顯示名稱', 'Cat');
    const request = save('/api/v1/users');
    expect(request.request.method).toBe('POST');
    request.flush({ ...amy, id: 'id-cat' }, { status: 201, statusText: 'Created' });
  });

  it.each([
    ['an ?id= query parameter', `/users/${amyId}/edit?id=${bobId}`],
    ['an ;id= matrix parameter', `/users/${amyId};id=${bobId}/edit`],
    ['an ;id= matrix parameter on the last segment', `/users/${amyId}/edit;id=${bobId}`],
  ])('edits the person in the path, never one named by %s', async (_, url) => {
    await harness.navigateByUrl(url);
    http.expectOne(`/api/v1/users/${amyId}`).flush(amy);
    await harness.fixture.whenStable();
    const request = save(`/api/v1/users/${amyId}`);
    expect(request.request.method).toBe('PUT');
    request.flush(amy);
  });

  it('resets blocked saves and untouched hints when switching people', async () => {
    await edit(amy);
    type('顯示名稱', '');
    saveButton()!.click();
    await harness.fixture.whenStable();
    expect(formItem('顯示名稱').textContent).toContain('請填寫顯示名稱');

    await edit({ ...amy, id: bobId, displayName: '名'.repeat(101) });
    expect(field('顯示名稱').classList.contains('ng-untouched')).toBe(true);
    expect(formItem('顯示名稱').textContent).not.toContain('顯示名稱最多');
    field('顯示名稱').focus();
    type('顯示名稱', '名'.repeat(102));
    await harness.fixture.whenStable();
    expect(formItem('顯示名稱').textContent).not.toContain('顯示名稱最多');
    field('顯示名稱').blur();
    await harness.fixture.whenStable();
    expect(formItem('顯示名稱').textContent).toContain('顯示名稱最多 100 字');
    type('顯示名稱', '');
    await harness.fixture.whenStable();
    expect(formItem('顯示名稱').textContent).not.toContain('請填寫顯示名稱');
  });

  it('loads the next person when the address moves to them', async () => {
    await edit(amy);
    await edit({ ...amy, id: bobId, displayName: 'Bob' });
    expect(field('顯示名稱').value).toBe('Bob');
  });

  describe('an answer for a form the person has left', () => {
    const bob: User = { ...amy, id: bobId, displayName: 'Bob' };
    const nameRefused = {
      type: 'about:blank',
      title: '資料有誤',
      status: 422,
      code: 'platform.invalid_input',
      errors: [{ field: 'displayName', code: 'platform.name_invalid', message: '名稱不正確' }],
    };

    // Bob's form as it should be: editable, no messages from Amy's save.
    async function expectBobUntouched(): Promise<void> {
      await harness.fixture.whenStable();
      expect(field('顯示名稱').value).toBe('Bob');
      expect(field('顯示名稱').disabled).toBe(false);
      expect(saveButton()!.disabled).toBe(false);
      expect(page().querySelector('nz-alert')).toBeNull();
      expect(formItem('顯示名稱').textContent).not.toContain('名稱不正確');
    }

    it('is cancelled when the page moves to another person', async () => {
      await edit(amy);
      type('顯示名稱', 'Amy Lin');
      const amySave = save(`/api/v1/users/${amyId}`);
      await edit(bob);
      // Amy's answer can no longer reach Bob's form.
      expect(amySave.cancelled).toBe(true);
      await expectBobUntouched();
    });

    it('is dropped when it arrives after the address moved, before the page rendered', async () => {
      await edit(amy);
      type('顯示名稱', 'Amy Lin');
      const amySave = save(`/api/v1/users/${amyId}`);
      await TestBed.inject(Router).navigateByUrl(`/users/${bobId}/edit`);
      // The page has not rendered since, so it has not cancelled yet.
      expect(amySave.cancelled).toBe(false);
      amySave.flush(nameRefused, {
        status: 422,
        statusText: 'Unprocessable',
        headers: problemHeaders,
      });
      // Renders now, which starts loading Bob.
      TestBed.tick();
      http.expectOne(`/api/v1/users/${bobId}`).flush(bob);
      await expectBobUntouched();
    });

    it("leaves the last person's refusal behind", async () => {
      await edit(amy);
      save(`/api/v1/users/${amyId}`).flush(nameRefused, {
        status: 422,
        statusText: 'Unprocessable',
        headers: problemHeaders,
      });
      await harness.fixture.whenStable();
      expect(page().querySelector('nz-alert')?.textContent).toContain('資料有誤');
      await edit(bob);
      await expectBobUntouched();
    });

    it('does not take the person away from the next new person', async () => {
      await harness.navigateByUrl('/users/new');
      type('Email', 'cat@example.com');
      type('顯示名稱', 'Cat');
      const catSave = save('/api/v1/users');
      await harness.navigateByUrl('/users');
      await harness.navigateByUrl('/users/new');
      type('Email', 'dan@example.com');
      type('顯示名稱', 'Dan');
      // Cat's success would have navigated to the list, losing Dan.
      expect(catSave.cancelled).toBe(true);
      await harness.fixture.whenStable();
      expect(TestBed.inject(Router).url).toBe('/users/new');
      expect(field('顯示名稱').value).toBe('Dan');
    });
  });

  it('locks the email of a person who has logged in', async () => {
    await edit(amy);
    expect(field('Email').disabled).toBe(true);
    expect(formItem('Email').textContent).toContain(
      '已登入過的人員，email 隨 Google 帳號同步，無法修改',
    );
    expect(field('顯示名稱').disabled).toBe(false);
  });

  it('lets the email change before the person first logs in', async () => {
    await edit({ ...amy, status: 'pending', emailEditable: true });
    expect(field('Email').disabled).toBe(false);
    expect(page().textContent).not.toContain('無法修改');
  });

  it('saves changes with PUT, including the locked email', async () => {
    await edit(amy);
    type('顯示名稱', 'Amy Lin');
    const request = save(`/api/v1/users/${amyId}`);
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ email: 'amy@example.com', displayName: 'Amy Lin' });
    expect(request.request.headers.has('Idempotency-Key')).toBe(false);
    request.flush({ ...amy, displayName: 'Amy Lin' });
    await harness.fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe('/users');
  });

  it('locks the form while saving changes, then unlocks what may change after a refusal', async () => {
    await edit(amy);
    type('顯示名稱', 'Amy Lin');
    const request = save(`/api/v1/users/${amyId}`);
    await harness.fixture.whenStable();
    expect(field('顯示名稱').disabled).toBe(true);
    expect(saveButton()!.disabled).toBe(true);

    request.flush(
      {
        type: 'about:blank',
        title: '資料有誤',
        status: 422,
        code: 'platform.invalid_input',
        errors: [{ field: 'displayName', code: 'platform.name_invalid', message: '名稱不正確' }],
      },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(field('顯示名稱').disabled).toBe(false);
    expect(field('顯示名稱').value).toBe('Amy Lin');
    expect(formItem('顯示名稱').textContent).toContain('名稱不正確');
    // Locked by the backend (emailEditable), not by the request.
    expect(field('Email').disabled).toBe(true);
    expect(saveButton()!.disabled).toBe(false);
  });

  // The frame keeps the form while the same person reloads (viewStateFor);
  // filling it again would overwrite the edit and drop the backend's error.
  it("keeps the person's edit and its field error when the same person reloads", async () => {
    await edit(amy);
    type('顯示名稱', 'Amy Lin');
    save(`/api/v1/users/${amyId}`).flush(
      {
        type: 'about:blank',
        title: '資料有誤',
        status: 422,
        code: 'platform.invalid_input',
        errors: [{ field: 'displayName', code: 'platform.name_invalid', message: '名稱不正確' }],
      },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(formItem('顯示名稱').textContent).toContain('名稱不正確');

    // Nothing on this page reloads the person yet; the test reloads them
    // as a page that does (e.g. after a row action) would.
    const component = harness.routeDebugElement!.componentInstance as {
      person: { reload(): boolean };
    };
    expect(component.person.reload()).toBe(true);
    // Renders, which sends the GET; whenStable would wait for its answer.
    TestBed.tick();
    expect(page().querySelector('form')).not.toBeNull();
    // A new object, as from the network: the same one would not count as a change.
    http.expectOne(`/api/v1/users/${amyId}`).flush({ ...amy });
    await harness.fixture.whenStable();
    expect(field('顯示名稱').value).toBe('Amy Lin');
    expect(formItem('顯示名稱').textContent).toContain('名稱不正確');
    expect(field('顯示名稱').disabled).toBe(false);
  });

  for (const title of ['輸入有誤', '資料不符']) {
    it(`keeps the locked email alert when display name shows the same error (title: ${title})`, async () => {
      await edit(amy);
      const message = '資料不符';
      const code = 'platform.invalid_input';
      save(`/api/v1/users/${amyId}`).flush(
        {
          type: 'about:blank',
          title,
          status: 422,
          code,
          errors: ['email', 'displayName'].map((field) => ({ field, code, message })),
        },
        { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
      );
      await harness.fixture.whenStable();
      expect(field('Email').disabled).toBe(true);
      expect(formItem('顯示名稱').textContent).toContain(message);
      const alerts = Array.from(page().querySelectorAll('nz-alert'), (alert) =>
        alert.textContent.trim(),
      );
      expect(alerts).toEqual(title === message ? [message] : [title, message]);
    });
  }

  it('keeps a title matching a locked email error exactly once above the form', async () => {
    await edit(amy);
    const title = '不能修改 email';
    const code = 'platform.invalid_input';
    save(`/api/v1/users/${amyId}`).flush(
      {
        type: 'about:blank',
        title,
        status: 422,
        code,
        errors: [{ field: 'email', code, message: title }],
      },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(page().querySelectorAll('nz-alert')).toHaveLength(1);
    expect(page().querySelector('nz-alert')?.textContent).toContain(title);
    expect(formItem('Email').textContent).not.toContain(title);
  });

  it('shows an error for the locked email above the form', async () => {
    await edit(amy);
    save(`/api/v1/users/${amyId}`).flush(
      {
        type: 'about:blank',
        title: '資料有誤',
        status: 422,
        code: 'platform.invalid_input',
        errors: [{ field: 'email', code: 'platform.email_invalid', message: 'email 格式不正確' }],
      },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    // The field is disabled, and a disabled field shows no error.
    const alerts = [...page().querySelectorAll('nz-alert')].map((a) => a.textContent);
    expect(alerts).toEqual([
      expect.stringContaining('資料有誤'),
      expect.stringContaining('email 格式不正確'),
    ]);
  });

  it('is read-only when the backend does not allow updating the person', async () => {
    await edit({ ...amy, allowedActions: [], emailEditable: true });
    expect(field('Email').disabled).toBe(true);
    expect(field('顯示名稱').disabled).toBe(true);
    expect(saveButton()).toBeUndefined();
  });

  // The generated client puts the id into the request's path as it is, so
  // an id from the address that is not a UUID could name another person:
  // GET /api/v1/users/x/../<id> is normalized to /api/v1/users/<id>.
  it.each([
    ['encoded path separators', `/users/extra%2F..%2F${amyId}/edit`],
    ['an encoded parent segment', '/users/%2E%2E/edit'],
    ['an id that is not a UUID', '/users/not-a-uuid/edit'],
  ])('sends nothing for an address with %s, and says the person is not found', async (_, url) => {
    await harness.navigateByUrl(url);
    await harness.fixture.whenStable();
    // Not to Amy, nor anywhere else.
    expect(http.match(() => true)).toEqual([]);
    expect(page().textContent).toContain('找不到此人員');
    // Not a create form either: that would save a new person.
    expect(page().querySelector('h1')?.textContent).toBe('編輯人員');
    expect(page().querySelector('form')).toBeNull();
    expect(saveButton()).toBeUndefined();
  });

  it('says so when the person does not exist', async () => {
    await harness.navigateByUrl(`/users/${goneId}/edit`);
    http.expectOne(`/api/v1/users/${goneId}`).flush(
      {
        type: 'about:blank',
        title: '找不到此人員',
        status: 404,
        code: 'platform.user_not_found',
      },
      { status: 404, statusText: 'Not Found', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(page().textContent).toContain('找不到此人員');
    expect(page().querySelector('form')).toBeNull();
  });
});
