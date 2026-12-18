import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import type { User } from '../../../api/generated/client/model';
import { UserRolesPage } from './user-roles-page';

@Component({ template: '' })
class Elsewhere {}

const amy: User = {
  id: 'id-amy',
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
    const request = http.expectOne('/api/v1/users/id-amy/roles');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ roles: ['admin', 'leasing_staff'] });
    request.flush({ ...amy, roles: ['admin', 'leasing_staff'] });
    await harness.fixture.whenStable();
    // Back to the list it came from.
    expect(TestBed.inject(Router).url).toBe('/users?q=a');
  });

  it('shows the backend message when it refuses', async () => {
    await open({ ...amy, id: 'u0' });
    checkbox('管理員').click();
    saveButton()!.click();
    http.expectOne('/api/v1/users/u0/roles').flush(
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
    expect(TestBed.inject(Router).url).toBe('/users/u0/roles?q=a');
  });

  it('shows every error the backend gives for the roles under the boxes', async () => {
    await open(amy);
    saveButton()!.click();
    http.expectOne('/api/v1/users/id-amy/roles').flush(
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

  it('takes the person from the path, never from an ?id= query parameter', async () => {
    // open() expects GET /users/id-amy; afterEach fails on any request for id-bob.
    await open(amy, 'id=id-bob');
    saveButton()!.click();
    http.expectOne('/api/v1/users/id-amy/roles').flush(amy);
    await harness.fixture.whenStable();
  });

  it('is read-only when the backend does not allow assigning roles', async () => {
    await open({ ...amy, allowedActions: [] });
    expect(checkbox('管理員').disabled).toBe(true);
    expect(saveButton()).toBeUndefined();
  });
});
