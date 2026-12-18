import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { Component, inject } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';

import type { User } from '../../../api/generated/client/model';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { UserRolesDialog } from './user-roles-dialog';

// Person ids are UUIDs, as the contract declares.
const amyId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0001';
const bobId = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0002';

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

const rolesRefused = {
  type: 'about:blank',
  title: '資料有誤',
  status: 422,
  code: 'platform.invalid_input',
  errors: [{ field: 'roles', code: 'platform.role_unknown', message: '角色不存在' }],
};
const unprocessable = { status: 422, statusText: 'Unprocessable', headers: problemHeaders };

const roleList = {
  items: [
    { code: 'admin', name: '管理員' },
    { code: 'scrivener_staff', name: '代書人員' },
    { code: 'leasing_staff', name: '租賃人員' },
  ],
};

// The page the dialog opens from, as the people list opens it.
@Component({ template: '', imports: [NzModalModule], providers: [DialogForm] })
class Page {
  readonly dialogForm = inject(DialogForm);
}

describe('UserRolesDialog', () => {
  let http: HttpTestingController;
  let fixture: ComponentFixture<Page>;
  // The people the page's continuation got, in order.
  let saved: User[];

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(Page);
    saved = [];
  });

  afterEach(() => http.verify());

  // Opens the dialog for `person` as the people list does (title from
  // its row, data only the id) and returns its two loads, unanswered.
  async function openLoading(person: User): Promise<{ person: TestRequest; roles: TestRequest }> {
    fixture.componentInstance.dialogForm.open({
      title: `指派角色：${person.displayName}`,
      content: UserRolesDialog,
      data: { id: person.id },
      saved: (result) => saved.push(result),
    });
    const personLoad = await vi.waitFor(() => http.expectOne(`/api/v1/users/${person.id}`));
    expect(personLoad.request.method).toBe('GET');
    const roles = await vi.waitFor(() => http.expectOne('/api/v1/roles'));
    return { person: personLoad, roles };
  }

  // The dialog, once its footer has rendered, whatever its body shows.
  async function dialogShown(): Promise<Element> {
    return vi.waitFor(() => {
      const element = document.querySelector('.ant-modal');
      if (!element?.querySelector('.ant-modal-footer button')) throw new Error('no dialog yet');
      return element;
    });
  }

  // Opens the dialog for `person`, answers the person with `loaded` (the
  // person as the backend has them now) and the role list.
  async function open(person: User, loaded: User = person): Promise<Element> {
    const loads = await openLoading(person);
    loads.person.flush(loaded);
    loads.roles.flush(roleList);
    return vi.waitFor(() => {
      const shown = document.querySelector('.ant-modal');
      if (!shown?.querySelector('input[type="checkbox"]')) throw new Error('no boxes yet');
      return shown;
    });
  }

  async function settle(): Promise<void> {
    await fixture.whenStable();
  }

  async function closed(): Promise<void> {
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
  }

  // The checkbox labelled with the role name.
  function checkbox(shown: Element, name: string): HTMLInputElement {
    const label = [...shown.querySelectorAll('label')].find((l) => l.textContent?.trim() === name);
    return label!.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
  }

  function button(shown: Element, text: string): HTMLButtonElement | undefined {
    return [...shown.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent?.trim() === text,
    );
  }

  function footer(shown: Element): string[] {
    return [...shown.querySelectorAll('.ant-modal-footer button')].map(
      (b) => b.textContent?.trim() ?? '',
    );
  }

  // Presses 儲存 and returns the request it sends for the person `id`.
  function save(shown: Element, id: string): TestRequest {
    button(shown, '儲存')!.click();
    return http.expectOne(`/api/v1/users/${id}/roles`);
  }

  it('names the person in the title and checks their current roles', async () => {
    const shown = await open(amy);
    expect(shown.querySelector('.ant-modal-title')?.textContent?.trim()).toBe('指派角色：Amy');
    expect(checkbox(shown, '管理員').checked).toBe(true);
    expect(checkbox(shown, '代書人員').checked).toBe(false);
    expect(checkbox(shown, '租賃人員').checked).toBe(false);
    await vi.waitFor(() => expect(footer(shown)).toEqual(['取消', '儲存']));
    button(shown, '取消')!.click();
    await closed();
  });

  it('sends the full set of checked roles, then closes and continues with the person', async () => {
    const shown = await open(amy);
    checkbox(shown, '租賃人員').click();
    const request = save(shown, amyId);
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ roles: ['admin', 'leasing_staff'] });
    const updated = { ...amy, roles: ['admin' as const, 'leasing_staff' as const] };
    request.flush(updated);
    await closed();
    expect(saved).toEqual([updated]);
  });

  it('sends for the person it was opened with', async () => {
    const bob: User = { ...amy, id: bobId, displayName: 'Bob', roles: [] };
    const shown = await open(bob);
    save(shown, bobId).flush(bob);
    await closed();
    expect(saved).toEqual([bob]);
  });

  it('shows the backend message at the top and stays open when it refuses', async () => {
    const shown = await open(amy);
    checkbox(shown, '管理員').click();
    save(shown, amyId).flush(
      {
        type: 'about:blank',
        title: '不能移除自己的管理員角色',
        status: 409,
        code: 'platform.user_self_admin_removal',
      },
      { status: 409, statusText: 'Conflict', headers: problemHeaders },
    );
    await settle();
    await vi.waitFor(() =>
      expect(shown.querySelector('nz-alert')?.textContent).toContain('不能移除自己的管理員角色'),
    );
    expect(document.querySelector('.ant-modal')).toBe(shown);
    expect(saved).toEqual([]);
    button(shown, '取消')!.click();
    await closed();
  });

  it('shows every error the backend gives for the roles under the boxes', async () => {
    const shown = await open(amy);
    save(shown, amyId).flush(
      {
        ...rolesRefused,
        errors: [
          { field: 'roles', code: 'platform.role_unknown', message: '角色不存在' },
          { field: 'roles', code: 'platform.role_conflict', message: '角色不能同時指派' },
        ],
      },
      unprocessable,
    );
    await settle();
    await vi.waitFor(() => {
      const rolesItem = shown.querySelector('nz-form-item')!.textContent;
      expect(rolesItem).toContain('角色不存在');
      expect(rolesItem).toContain('角色不能同時指派');
    });
    // Under the boxes, not above them as well.
    expect([...shown.querySelectorAll('nz-alert')].map((a) => a.textContent?.trim())).toEqual([
      '資料有誤',
    ]);
    button(shown, '取消')!.click();
    await closed();
  });

  it('is read-only when the backend does not allow assigning roles', async () => {
    const shown = await open({ ...amy, allowedActions: [] });
    expect(checkbox(shown, '管理員').disabled).toBe(true);
    await vi.waitFor(() => expect(footer(shown)).toEqual(['關閉']));
    expect(button(shown, '儲存')).toBeUndefined();
    button(shown, '關閉')!.click();
    await closed();
  });

  it('locks the boxes while saving, and unlocks them after a refusal', async () => {
    const shown = await open(amy);
    const request = save(shown, amyId);
    await settle();
    expect(checkbox(shown, '管理員').disabled).toBe(true);
    await vi.waitFor(() => expect(button(shown, '儲存')!.disabled).toBe(true));
    request.flush(
      { type: 'about:blank', title: '資料有誤', status: 422, code: 'platform.invalid_input' },
      unprocessable,
    );
    await settle();
    expect(checkbox(shown, '管理員').disabled).toBe(false);
    await vi.waitFor(() => expect(button(shown, '儲存')!.disabled).toBe(false));
    button(shown, '取消')!.click();
    await closed();
  });

  it('sends one request when 儲存 is pressed twice before the dialog renders', async () => {
    const shown = await open(amy);
    button(shown, '儲存')!.click();
    button(shown, '儲存')!.click();
    // expectOne fails if there were two requests.
    http.expectOne(`/api/v1/users/${amyId}/roles`).flush(amy);
    await closed();
    expect(saved).toEqual([amy]);
  });

  it('shows 載入中 until the role list loads, with no boxes and no 儲存', async () => {
    const { person, roles } = await openLoading(amy);
    person.flush(amy);
    const shown = await dialogShown();
    // Once the person has loaded: whether 取消 or 關閉 depends on them.
    await vi.waitFor(() => expect(footer(shown)).toEqual(['取消']));
    expect(shown.querySelector('app-view-state')?.textContent).toContain('載入中');
    expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
    expect(footer(shown)).toEqual(['取消']);
    roles.flush({ items: [{ code: 'admin', name: '管理員' }] });
    await vi.waitFor(() => expect(checkbox(shown, '管理員').checked).toBe(true));
    expect(footer(shown)).toEqual(['取消', '儲存']);
    button(shown, '取消')!.click();
    await closed();
  });

  it('shows the backend message when the role list fails, with no 儲存', async () => {
    const { person, roles } = await openLoading(amy);
    person.flush(amy);
    roles.flush(
      { type: 'about:blank', title: '系統忙碌中', status: 503, code: 'platform.unavailable' },
      { status: 503, statusText: 'Unavailable', headers: problemHeaders },
    );
    const shown = await vi.waitFor(() => {
      const element = document.querySelector('.ant-modal');
      if (!element?.querySelector('app-view-state nz-alert')) throw new Error('no error yet');
      return element;
    });
    expect(shown.querySelector('app-view-state nz-alert')?.textContent).toContain('系統忙碌中');
    expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
    expect(footer(shown)).toEqual(['取消']);
    button(shown, '取消')!.click();
    await closed();
  });

  describe('the person, loaded when the dialog opens', () => {
    // Amy as the backend has her now: someone changed her roles since
    // the list loaded.
    const amyNow: User = { ...amy, email: 'amy.lin@example.com', roles: ['scrivener_staff'] };

    it('checks the roles the person has now, and saves from them', async () => {
      const shown = await open(amy, amyNow);
      expect(checkbox(shown, '管理員').checked).toBe(false);
      expect(checkbox(shown, '代書人員').checked).toBe(true);
      expect(checkbox(shown, '租賃人員').checked).toBe(false);
      checkbox(shown, '租賃人員').click();
      const request = save(shown, amyId);
      expect(request.request.method).toBe('PUT');
      expect(request.request.body).toEqual({ roles: ['scrivener_staff', 'leasing_staff'] });
      request.flush(amyNow);
      await closed();
      expect(saved).toEqual([amyNow]);
    });

    it('shows the Email above the boxes, so two people of one name can be told apart', async () => {
      const shown = await open(amy, amyNow);
      const email = shown.querySelector('nz-descriptions');
      expect(email?.querySelector('.ant-descriptions-item-label')?.textContent?.trim()).toBe(
        'Email',
      );
      expect(email?.querySelector('.ant-descriptions-item-content')?.textContent?.trim()).toBe(
        'amy.lin@example.com',
      );
      const blocks = [...shown.querySelector('app-dialog-form')!.children].map((c) =>
        c.tagName.toLowerCase(),
      );
      expect(blocks).toEqual(['nz-descriptions', 'form']);
      button(shown, '取消')!.click();
      await closed();
    });

    it('is read-only when the backend no longer allows assigning roles', async () => {
      const shown = await open(amy, { ...amyNow, allowedActions: [] });
      expect(checkbox(shown, '代書人員').disabled).toBe(true);
      await vi.waitFor(() => expect(footer(shown)).toEqual(['關閉']));
      expect(button(shown, '儲存')).toBeUndefined();
      button(shown, '關閉')!.click();
      await closed();
    });

    it('offers 儲存 when the backend now allows it', async () => {
      const shown = await open({ ...amy, allowedActions: [] }, amy);
      expect(checkbox(shown, '管理員').disabled).toBe(false);
      await vi.waitFor(() => expect(footer(shown)).toEqual(['取消', '儲存']));
      button(shown, '取消')!.click();
      await closed();
    });

    it('shows 載入中 until the person loads, with no boxes and no 儲存', async () => {
      const { person, roles } = await openLoading(amy);
      roles.flush(roleList);
      const shown = await dialogShown();
      // Rendered with the role list in: only the person is still loading.
      TestBed.tick();
      expect(shown.querySelector('app-view-state')?.textContent).toContain('載入中');
      expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
      expect(shown.querySelector('nz-descriptions')).toBeNull();
      expect(button(shown, '儲存')).toBeUndefined();
      person.flush(amyNow);
      await vi.waitFor(() => expect(checkbox(shown, '代書人員').checked).toBe(true));
      await vi.waitFor(() => expect(footer(shown)).toEqual(['取消', '儲存']));
      button(shown, '取消')!.click();
      await closed();
    });

    it('shows not found when the person is gone, with no boxes and no 儲存', async () => {
      const { person, roles } = await openLoading(amy);
      roles.flush(roleList);
      person.flush(
        {
          type: 'about:blank',
          title: '找不到此人員',
          status: 404,
          code: 'platform.user_not_found',
        },
        { status: 404, statusText: 'Not Found', headers: problemHeaders },
      );
      const shown = await dialogShown();
      await vi.waitFor(() =>
        expect(shown.querySelector('app-view-state nz-result')?.textContent).toContain(
          '找不到此人員',
        ),
      );
      expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
      expect(button(shown, '儲存')).toBeUndefined();
      button(shown, '關閉')!.click();
      await closed();
    });

    it('shows the backend message when the person fails to load, with no 儲存', async () => {
      const { person, roles } = await openLoading(amy);
      roles.flush(roleList);
      person.flush(
        { type: 'about:blank', title: '系統忙碌中', status: 503, code: 'platform.unavailable' },
        { status: 503, statusText: 'Unavailable', headers: problemHeaders },
      );
      const shown = await dialogShown();
      await vi.waitFor(() =>
        expect(shown.querySelector('app-view-state nz-alert')?.textContent).toContain('系統忙碌中'),
      );
      expect(shown.querySelector('app-view-state nz-result')).toBeNull();
      expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
      expect(button(shown, '儲存')).toBeUndefined();
      button(shown, '關閉')!.click();
      await closed();
    });
  });

  describe('a save for a person the dialog has left', () => {
    let success: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
      success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    });

    it('is cancelled when the person closes the dialog', async () => {
      const shown = await open(amy);
      const amySave = save(shown, amyId);
      button(shown, '取消')!.click();
      await closed();
      expect(amySave.cancelled).toBe(true);
      expect(saved).toEqual([]);
      expect(success).not.toHaveBeenCalled();
    });

    it.each([
      ['a success', (amySave: TestRequest) => amySave.flush(amy)],
      ['a refusal', (amySave: TestRequest) => amySave.flush(rolesRefused, unprocessable)],
    ])('drops %s that arrives while the dialog closes', async (_, answer) => {
      const shown = await open(amy);
      const amySave = save(shown, amyId);
      button(shown, '取消')!.click();
      // Cancelled the moment it starts to close, while it is still on
      // screen: the answer can no longer arrive.
      expect(document.querySelector('.ant-modal')).toBe(shown);
      expect(amySave.cancelled).toBe(true);
      expect(() => answer(amySave)).toThrow('Cannot flush a cancelled request.');
      await settle();
      // Nothing changed: no alert, the boxes still locked.
      expect(shown.querySelector('nz-alert')).toBeNull();
      expect(checkbox(shown, '管理員').disabled).toBe(true);
      await closed();
      expect(saved).toEqual([]);
      expect(success).not.toHaveBeenCalled();
    });

    it('neither continues nor says 已儲存 once the page has gone', async () => {
      const shown = await open(amy);
      const amySave = save(shown, amyId);
      fixture.destroy();
      await closed();
      // Its answer can no longer reach a dialog that is gone.
      expect(amySave.cancelled).toBe(true);
      expect(saved).toEqual([]);
      expect(success).not.toHaveBeenCalled();
    });
  });
});
