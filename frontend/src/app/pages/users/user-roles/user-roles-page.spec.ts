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
import { NzMessageService } from 'ng-zorro-antd/message';

import type { User } from '../../../api/generated/client/model';
import { UserRolesPage } from './user-roles-page';

@Component({ template: '' })
class Elsewhere {}

// Person ids are UUIDs, as the contract declares; the page sends no other.
const amyId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0001';
const bobId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0002';
const selfId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0003';

const problemHeaders = { 'Content-Type': 'application/problem+json' };

const amy: User = {
  id: amyId,
  email: 'amy@example.com',
  displayName: 'Amy',
  status: 'active',
  roles: ['admin'],
  createdAt: '2026-12-18T03:35:00Z',
  allowedActions: ['platform.user.assign_roles'],
  emailEditable: false,
};

describe('UserRolesPage', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [
            { path: 'users/:id/roles', component: UserRolesPage },
            { path: '**', component: Elsewhere },
          ],
          withComponentInputBinding(),
        ),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  // Opens the page for `person` and answers its two requests.
  async function open(person: User, query = 'q=a'): Promise<void> {
    await harness.navigateByUrl(`/users/${person.id}/roles?${query}`);
    http.expectOne(`/api/v1/users/${person.id}`).flush(person);
    http.expectOne('/api/v1/roles').flush({
      items: [
        { code: 'admin', name: '管理員' },
        { code: 'scrivener_staff', name: '代書人員' },
        { code: 'leasing_staff', name: '租賃人員' },
      ],
    });
    await harness.fixture.whenStable();
  }

  function page(): HTMLElement {
    return harness.routeNativeElement as HTMLElement;
  }

  // The checkbox labelled with the role name.
  function checkbox(name: string): HTMLInputElement {
    const label = [...page().querySelectorAll('label')].find((l) => l.textContent?.trim() === name);
    return label!.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
  }

  function saveButton(): HTMLButtonElement | undefined {
    return [...page().querySelectorAll('button')].find((b) => b.textContent?.trim() === '儲存');
  }

  // Presses 儲存 and returns the request it sends for the person `id`.
  function save(id: string): TestRequest {
    saveButton()!.click();
    return http.expectOne(`/api/v1/users/${id}/roles`);
  }

  it('shows the person and checks their current roles', async () => {
    await open(amy);
    expect(page().textContent).toContain('Amy');
    expect(page().textContent).toContain('amy@example.com');
    expect(checkbox('管理員').checked).toBe(true);
    expect(checkbox('代書人員').checked).toBe(false);
    expect(checkbox('租賃人員').checked).toBe(false);
  });

  it('sends the full set of checked roles', async () => {
    await open(amy);
    checkbox('租賃人員').click();
    saveButton()!.click();
    const request = http.expectOne(`/api/v1/users/${amyId}/roles`);
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ roles: ['admin', 'leasing_staff'] });
    request.flush({ ...amy, roles: ['admin', 'leasing_staff'] });
    await harness.fixture.whenStable();
    // Back to the list it came from.
    expect(TestBed.inject(Router).url).toBe('/users?q=a');
  });

  it('shows the backend message when it refuses', async () => {
    await open({ ...amy, id: selfId });
    checkbox('管理員').click();
    saveButton()!.click();
    http.expectOne(`/api/v1/users/${selfId}/roles`).flush(
      {
        type: 'about:blank',
        title: '不能移除自己的管理員角色',
        status: 409,
        code: 'platform.cannot_remove_own_admin',
      },
      {
        status: 409,
        statusText: 'Conflict',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    await harness.fixture.whenStable();
    expect(page().querySelector('nz-alert')?.textContent).toContain('不能移除自己的管理員角色');
    expect(TestBed.inject(Router).url).toBe(`/users/${selfId}/roles?q=a`);
  });

  it('shows every error the backend gives for the roles under the boxes', async () => {
    await open(amy);
    saveButton()!.click();
    http.expectOne(`/api/v1/users/${amyId}/roles`).flush(
      {
        type: 'about:blank',
        title: '資料有誤',
        status: 422,
        code: 'platform.invalid_input',
        errors: [
          { field: 'roles', code: 'platform.role_unknown', message: '角色不存在' },
          { field: 'roles', code: 'platform.role_conflict', message: '角色不能同時指派' },
        ],
      },
      {
        status: 422,
        statusText: 'Unprocessable',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    await harness.fixture.whenStable();
    const rolesItem = page().querySelector('nz-form-item')!.textContent;
    expect(rolesItem).toContain('角色不存在');
    expect(rolesItem).toContain('角色不能同時指派');
  });

  // The frame keeps the form while the same person reloads (viewStateFor);
  // checking the boxes again would undo the change and drop the backend's error.
  it('keeps the changed boxes and their error when the same person reloads', async () => {
    await open(amy);
    checkbox('租賃人員').click();
    save(amyId).flush(
      {
        type: 'about:blank',
        title: '資料有誤',
        status: 422,
        code: 'platform.invalid_input',
        errors: [{ field: 'roles', code: 'platform.role_conflict', message: '角色不能同時指派' }],
      },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(page().querySelector('nz-form-item')!.textContent).toContain('角色不能同時指派');

    // Nothing on this page reloads the person yet; the test reloads them
    // as a page that does would.
    const component = harness.routeDebugElement!.componentInstance as {
      person: { reload(): boolean; status(): string };
    };
    expect(component.person.reload()).toBe(true);
    // Renders, which sends the GET; whenStable would wait for its answer.
    TestBed.tick();
    expect(component.person.status()).toBe('reloading');
    expect(page().querySelector('form')).not.toBeNull();
    // A new object, as from the network: the same one would not count as a change.
    http.expectOne(`/api/v1/users/${amyId}`).flush({ ...amy });
    await harness.fixture.whenStable();
    expect(component.person.status()).toBe('resolved');
    expect(checkbox('管理員').checked).toBe(true);
    expect(checkbox('租賃人員').checked).toBe(true);
    expect(checkbox('租賃人員').disabled).toBe(false);
    expect(page().querySelector('nz-form-item')!.textContent).toContain('角色不能同時指派');
  });

  it('takes the person from the path, never from an ?id= query parameter', async () => {
    // open() expects GET /users/<amyId>; afterEach fails on any request for bob.
    await open(amy, `id=${bobId}`);
    saveButton()!.click();
    http.expectOne(`/api/v1/users/${amyId}/roles`).flush(amy);
    await harness.fixture.whenStable();
  });

  it('is read-only when the backend does not allow assigning roles', async () => {
    await open({ ...amy, allowedActions: [] });
    expect(checkbox('管理員').disabled).toBe(true);
    expect(saveButton()).toBeUndefined();
  });

  it('locks the boxes while saving, and unlocks them after a refusal', async () => {
    await open(amy);
    const request = save(amyId);
    await harness.fixture.whenStable();
    expect(checkbox('管理員').disabled).toBe(true);
    request.flush(
      { type: 'about:blank', title: '資料有誤', status: 422, code: 'platform.invalid_input' },
      { status: 422, statusText: 'Unprocessable', headers: problemHeaders },
    );
    await harness.fixture.whenStable();
    expect(checkbox('管理員').disabled).toBe(false);
  });

  it('sends one request when 儲存 is pressed twice before the page renders', async () => {
    await open(amy);
    saveButton()!.click();
    saveButton()!.click();
    // expectOne fails if there were two requests.
    http.expectOne(`/api/v1/users/${amyId}/roles`).flush(amy);
    await harness.fixture.whenStable();
  });

  describe('a save for a person the page has left', () => {
    const bob: User = {
      ...amy,
      id: bobId,
      email: 'bob@example.com',
      displayName: 'Bob',
      roles: [],
    };
    const rolesRefused = {
      type: 'about:blank',
      title: '資料有誤',
      status: 422,
      code: 'platform.invalid_input',
      errors: [{ field: 'roles', code: 'platform.role_unknown', message: '角色不存在' }],
    };
    let success: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
      success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    });

    // Bob's page as it should be: still there, editable, nothing from Amy's save.
    async function expectBobUntouched(): Promise<void> {
      await harness.fixture.whenStable();
      expect(TestBed.inject(Router).url).toBe(`/users/${bobId}/roles?q=a`);
      expect(success).not.toHaveBeenCalled();
      expect(page().textContent).toContain('bob@example.com');
      expect(checkbox('管理員').checked).toBe(false);
      expect(checkbox('管理員').disabled).toBe(false);
      expect(page().querySelector('nz-alert')).toBeNull();
      expect(page().querySelector('nz-form-item')!.textContent).not.toContain('角色不存在');
    }

    it('is cancelled when the page moves to another person', async () => {
      await open(amy);
      const amySave = save(amyId);
      // The router reuses the page; the roles stay loaded.
      await harness.navigateByUrl(`/users/${bobId}/roles?q=a`);
      http.expectOne(`/api/v1/users/${bobId}`).flush(bob);
      expect(amySave.cancelled).toBe(true);
      await expectBobUntouched();
    });

    it.each([
      ['a success', (amySave: TestRequest) => amySave.flush(amy)],
      [
        'a refusal',
        (amySave: TestRequest) =>
          amySave.flush(rolesRefused, {
            status: 422,
            statusText: 'Unprocessable',
            headers: problemHeaders,
          }),
      ],
    ])('drops %s that arrives after the move, before the page rendered', async (_, answer) => {
      await open(amy);
      const amySave = save(amyId);
      await TestBed.inject(Router).navigateByUrl(`/users/${bobId}/roles?q=a`);
      // The page has not rendered since, so it has not cancelled yet.
      expect(amySave.cancelled).toBe(false);
      answer(amySave);
      // Renders now, which starts loading Bob.
      TestBed.tick();
      http.expectOne(`/api/v1/users/${bobId}`).flush(bob);
      await expectBobUntouched();
    });

    it('neither navigates nor says 已儲存 once the person has left the page', async () => {
      await open(amy);
      const amySave = save(amyId);
      await harness.navigateByUrl('/elsewhere');
      // Its answer can no longer reach a page that is gone.
      expect(amySave.cancelled).toBe(true);
      await harness.fixture.whenStable();
      expect(TestBed.inject(Router).url).toBe('/elsewhere');
      expect(success).not.toHaveBeenCalled();
    });
  });

  // The generated client puts the id into the request's path as it is, so
  // an id from the address that is not a UUID could name another person:
  // GET /api/v1/users/x/../<id> is normalized to /api/v1/users/<id>, and
  // 儲存 would then replace that person's roles.
  it.each([
    ['encoded path separators', `/users/extra%2F..%2F${amyId}/roles`],
    ['an encoded parent segment', '/users/%2E%2E/roles'],
    ['an id that is not a UUID', '/users/not-a-uuid/roles'],
  ])('sends nothing for an address with %s, and says the person is not found', async (_, url) => {
    await harness.navigateByUrl(url);
    await harness.fixture.whenStable();
    // Not to Amy, nor anywhere else: no GET, and no way to the PUT.
    expect(http.match(() => true)).toEqual([]);
    expect(page().textContent).toContain('找不到此人員');
    expect(page().textContent).toContain('網址中的人員識別碼不正確。');
    expect(page().querySelector('form')).toBeNull();
    expect(saveButton()).toBeUndefined();
  });
});
