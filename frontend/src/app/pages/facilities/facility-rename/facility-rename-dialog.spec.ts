import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component, getDebugNode, inject } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NzModalModule, NzModalRef } from 'ng-zorro-antd/modal';
import { firstValueFrom } from 'rxjs';

import type { Facility } from '../../../api/generated/client/model';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { FacilityRenameDialog } from './facility-rename-dialog';

const item: Facility = {
  id: '0193f0a0-0000-7000-8000-000000000010',
  name: '冷氣',
  category: 'room',
  status: 'active',
  allowedActions: ['leasing.facility.rename'],
};

@Component({ template: '', imports: [NzModalModule], providers: [DialogForm] })
class Page {
  readonly dialog = inject(DialogForm);
}

describe('FacilityRenameDialog', () => {
  let http: HttpTestingController;
  let field: HTMLElement;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(Page);
    fixture.componentInstance.dialog.open({
      title: '改名：冷氣',
      content: FacilityRenameDialog,
      data: item,
      saved: () => {
        throw new Error('Unexpected successful rename');
      },
    });
    await fixture.whenStable();
    field = document.querySelector<HTMLElement>('[role="dialog"] nz-form-control')!;
  });

  afterEach(() => http.verify());

  function save(name: string) {
    const input = field.querySelector('input')!;
    input.value = name;
    input.dispatchEvent(new Event('input'));
    document.querySelector<HTMLButtonElement>('[role="dialog"] button.ant-btn-primary')!.click();
  }

  it('marks name as required on rename', () => {
    expect(
      field.closest('nz-form-item')?.querySelector('label[for="name"].ant-form-item-required'),
    ).toBeTruthy();
  });

  it('scrolls to the dialog alert when a save fails without field errors', async () => {
    const scroll = vi.fn();
    const original = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = scroll;
    try {
      save('床組');
      const title = '無法改名';
      http.expectOne('/api/v1/facilities/' + item.id + '/rename').flush(
        { type: 'about:blank', title, status: 403, code: 'platform.forbidden' },
        {
          status: 403,
          statusText: 'Forbidden',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await vi.waitFor(() => {
        const alert = field
          .closest('app-dialog-form')!
          .querySelector('nz-alert + form')?.previousElementSibling;
        expect(alert?.textContent).toContain(title);
        expect(scroll.mock.contexts).toEqual([alert]);
      });
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });

  it('focuses the rejected dialog input without repeating the title', async () => {
    save('床組');
    const code = 'leasing.facility_name_taken';
    const title = '此清單已有同名的設施';
    http.expectOne('/api/v1/facilities/' + item.id + '/rename').flush(
      {
        type: 'about:blank',
        title,
        status: 409,
        code,
        errors: [{ field: 'name', code, message: title }],
      },
      {
        status: 409,
        statusText: 'Conflict',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    // The frame defers field focus until the modal has applied its initial focus.
    const modal = getDebugNode(field)!.injector.get(NzModalRef);
    await firstValueFrom(modal.afterOpen);
    await vi.waitFor(() => {
      expect(field.textContent).toContain(title);
      expect(document.activeElement).toBe(field.querySelector('input'));
      expect(field.closest('app-dialog-form')!.querySelector('nz-alert')).toBeNull();
    });
  });

  it('shows the duplicate name error under the field on 409', async () => {
    save('床組');
    const req = http.expectOne({ method: 'POST', url: `/api/v1/facilities/${item.id}/rename` });
    expect(req.request.body).toEqual({ name: '床組' });
    const code = 'leasing.facility_name_taken';
    const message = '此清單已有同名的設施';
    req.flush(
      {
        type: 'about:blank',
        title: '無法改名',
        status: 409,
        code,
        errors: [{ field: 'name', code, message }],
      },
      {
        status: 409,
        statusText: 'Conflict',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    await vi.waitFor(() => {
      expect(field.querySelector('.ant-form-item-explain-error')?.textContent).toContain(message);
    });
  });

  it('shows the length hint and blocks a 21-character name', async () => {
    expect(field.querySelector('.ant-form-item-extra')?.textContent.trim()).toBe('最多 20 字');
    save('字'.repeat(21));
    await vi.waitFor(() => {
      expect(field.querySelector('.ant-form-item-explain-error')?.textContent).toContain(
        '名稱最多 20 字',
      );
    });
    http.expectNone(() => true);
  });
});
