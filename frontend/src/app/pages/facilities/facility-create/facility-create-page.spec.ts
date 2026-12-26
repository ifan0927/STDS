import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';

import { FacilityCreatePage } from './facility-create-page';

const url = '/api/v1/facilities';
const body = { category: 'room', name: '冷氣' } as const;

describe('FacilityCreatePage', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
  });

  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function open() {
    const fixture = TestBed.createComponent(FacilityCreatePage);
    await fixture.whenStable();
    const page = fixture.componentInstance;
    const http = TestBed.inject(HttpTestingController);
    const request = () => http.expectOne({ method: 'POST', url });
    return { fixture, page, http, request };
  }

  it.each(['category', 'name'])('marks %s as required on creation', async (id) => {
    const { fixture } = await open();
    expect(
      fixture.nativeElement.querySelector(`label[for="${id}"].ant-form-item-required`),
    ).not.toBeNull();
  });

  it('replaces a server error with a contract hint while the field stays invalid', async () => {
    const { fixture, page } = await open();
    const name = page['form'].controls.name;
    name.markAsDirty();
    name.setErrors({ server: ['duplicate'] });
    await fixture.whenStable();
    const tip = () =>
      fixture.nativeElement.querySelector('.ant-form-item-explain-error')?.textContent.trim();
    expect(tip()).toBe('duplicate');
    name.setErrors({ contract: '請填寫名稱' });
    await fixture.whenStable();
    expect(tip()).toBe('請填寫名稱');
  });

  it('blocks missing fields and names outside the generated pattern', async () => {
    const { page, http, fixture } = await open();
    page['save']();
    const { category, name } = page['form'].controls;
    expect(category.getError('contract')).toBe('請選擇類別');
    expect(name.getError('contract')).toBe('請填寫名稱');
    page['form'].setValue({ ...body, name: '字'.repeat(21) });
    page['save']();
    expect(name.getError('contract')).toBe('名稱最多 20 字');
    expect(fixture.nativeElement.textContent).toContain('最多 20 字');
    name.setValue(body.name);
    expect(name.errors).toBeNull();
    http.expectNone(url);
  });

  it('shows 已儲存 and returns to the filtered list on 201', async () => {
    const { page, request } = await open();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    page['form'].setValue(body);
    page['save']();
    expect(success).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    request().flush(
      { ...body, id: '1', status: 'active', allowedActions: [] },
      { status: 201, statusText: 'Created' },
    );
    expect(success).toHaveBeenCalledWith('已儲存');
    expect(navigate).toHaveBeenCalledWith(['/facilities'], { queryParamsHandling: 'preserve' });
  });

  it('unlocks after a lost response and a refused resend, then sends edits with a new key', async () => {
    const { page, request } = await open();
    page['form'].setValue(body);
    page['save']();
    const first = request();
    const key = first.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    first.error(new ProgressEvent('error'));
    expect(page['form'].disabled).toBe(true);

    page['submission'].resend(page['recovery'].saved);
    const retry = request();
    expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
    expect(retry.request.body).toEqual(body);
    retry.flush(
      {
        type: 'about:blank',
        title: '名稱重複',
        status: 409,
        code: 'leasing.facility_name_taken',
        operationRefused: true,
      },
      { status: 409, statusText: 'Conflict' },
    );
    expect(page['form'].controls.name.enabled).toBe(true);
    page['form'].controls.name.setValue('分離式冷氣');
    page['save']();
    const next = request();
    expect(next.request.body).toEqual({ ...body, name: '分離式冷氣' });
    expect(next.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(next.request.headers.get('Idempotency-Key')).not.toBe(key);
    next.error(new ProgressEvent('error'));
  });

  it('reuses the original facility and key only while the result is unknown', async () => {
    const { page, request, http, fixture } = await open();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    page['form'].setValue(body);
    page['save']();
    const first = request();
    const code = 'leasing.facility_name_taken';
    const message = '此清單已有同名的設施';
    const conflict = {
      type: 'about:blank',
      code,
      title: message,
      status: 409,
      errors: [{ field: 'name', code, message }],
    };
    const options = {
      status: 409,
      statusText: 'Conflict',
      headers: { 'Content-Type': 'application/problem+json' },
    };
    first.flush(conflict, options);
    await fixture.whenStable();
    expect(page['form'].controls.name.getError('server')).toEqual([message]);
    expect(
      fixture.nativeElement.querySelector('.ant-form-item-explain-error').textContent,
    ).toContain(message);

    const corrected = { ...body, name: '分離式冷氣' };
    page['form'].setValue(corrected);
    page['save']();
    page['save']();
    const next = request();
    const key = next.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    expect(first.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(key).not.toBe(first.request.headers.get('Idempotency-Key'));
    expect(next.request.body).toEqual(corrected);
    next.flush(null, { status: 503, statusText: 'Unavailable' });
    expect(page['form'].disabled).toBe(true);
    page['save']();
    http.expectNone(url);
    const resend = () => {
      page['submission'].resend(page['recovery'].saved);
      const retry = request();
      expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
      expect(retry.request.body).toEqual(corrected);
      return retry;
    };
    resend().flush(null, { status: 403, statusText: 'Forbidden' });
    expect(page['form'].disabled).toBe(true);
    resend().flush({ ...conflict, operationRefused: true }, options);
    expect(page['form'].enabled).toBe(true);

    page['save']();
    const fresh = request();
    expect(fresh.request.body).toEqual(corrected);
    expect(fresh.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(fresh.request.headers.get('Idempotency-Key')).not.toBe(key);
    fresh.flush(conflict, options);
    expect(navigate).not.toHaveBeenCalled();
  });
});
