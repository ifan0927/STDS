import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';

import { NzMessageService } from 'ng-zorro-antd/message';
import { of, throwError, Subject } from 'rxjs';
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { LeasingService } from '../../../api/generated/client';
import type {
  LeasePreview,
  LeaseDetails,
  PreviewRentAdjustmentParams,
} from '../../../api/generated/client/model';
import {
  adjustmentData,
  today,
  outdated,
  withoutPeriods,
} from '../../../../../e2e/ui-shots/adjust-rent-data';
import { id } from '../../../../../e2e/ui-shots/renewal-data';
import { AdjustRentPage } from './adjust-rent-page';

describe('AdjustRentPage', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(today));
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  function open(key = 'normal') {
    const data = adjustmentData(key === 'mixed');
    if (key === 'none') data.lease = withoutPeriods();
    if (key === 'blocked') data.lease = withoutPeriods('沒有未收款的期別可供調整');
    function reject(
      status: number,
      title: string,
      field?: string,
      code = 'leasing.lease_change_outdated',
    ) {
      if (field === 'fromChargeId') code = 'leasing.rent_period_unavailable';
      if (field === 'monthlyRent') code = 'leasing.lease_rent_unchanged';
      return throwError(
        () =>
          new HttpErrorResponse({
            status,
            headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
            error: {
              type: 'about:blank',
              status,
              title,
              code,
              operationRefused: true,
              errors: field ? [{ field, message: title, code }] : undefined,
            },
          }),
      );
    }
    const api = {
      getLease: vi.fn(() => {
        if (key === 'missing') return reject(404, '找不到租約');
        if (key === 'error') return reject(500, '無法讀取租約');
        return of(data.lease);
      }),
      previewRentAdjustment: vi.fn((_id: string, params: PreviewRentAdjustmentParams) =>
        of(data.preview(params.monthlyRent)),
      ),
      adjustRent: vi.fn(() => of(data.preview())),
    };
    const success = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: LeasingService, useValue: api },

        { provide: NzMessageService, useValue: { success } },
        {
          provide: ActivatedRoute,
          useValue: {
            routeConfig: { path: ':id' },
            url: of([{ path: id }]),
            snapshot: { data: { forbidden: key === 'forbidden' }, queryParams: { view: 'all' } },
          },
        },
      ],
    });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(AdjustRentPage);
    const page = fixture.componentInstance;
    const root: HTMLElement = fixture.nativeElement;
    fixture.detectChanges();
    fixture.detectChanges();
    function settle() {
      vi.advanceTimersByTime(301);
      fixture.detectChanges();
    }
    const button = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!;
    const rent = () => root.querySelector<HTMLInputElement>('#monthlyRent')!;
    function raise() {
      rent().value = '6000';
      rent().dispatchEvent(new Event('input'));
      fixture.detectChanges();
    }
    return { reject, api, data, page, root, button, rent, raise, settle, success, navigate };
  }

  it('offers only allowed periods and skips today in Taiwan', () => {
    const { page, root, data } = open('mixed');
    const charges = data.lease.charges;
    expect(page.periods().map((c) => c.startDate)).toEqual([
      '2026-06-01',
      '2026-07-01',
      '2026-08-01',
      '2026-11-01',
      '2026-12-01',
    ]);
    expect(page.form.getRawValue()).toEqual({ fromChargeId: charges[6].id, monthlyRent: 5800 });
    expect(root.textContent).toContain('2026-07-01 至 2026-07-31');
  });

  it('skips July when it is already July in Taiwan but still June in UTC', () => {
    vi.setSystemTime(new Date('2026-06-30T17:00:00Z'));
    const { page, data } = open();
    expect(page.fields.fromChargeId.value).toBe(data.lease.charges[7].id);
    expect(data.lease.charges[7].startDate).toBe('2026-08-01');
  });

  for (const [key, reason] of [
    ['blocked', '沒有未收款的期別可供調整'],
    ['none', '沒有可選擇的起始期別'],
  ]) {
    it('explains why there are no available periods: ' + key, () => {
      const { root, button, settle } = open(key);
      settle();
      expect(root.querySelector('form nz-alert')?.textContent).toContain(reason);
      expect(button().disabled).toBe(true);
    });
  }

  it('falls back to the first selectable period', () => {
    vi.setSystemTime(new Date('2027-01-01'));
    const { page, data } = open();
    expect(page.fields.fromChargeId.value).toBe(data.lease.charges[5].id);
  });

  it('cannot submit without a period', () => {
    const { page, button, api, settle } = open('none');
    settle();
    expect(page.fields.fromChargeId.value).toBe('');
    expect(button().disabled).toBe(true);
    expect(api.previewRentAdjustment).not.toHaveBeenCalled();
  });

  it('interleaves kept adjustments and reports paid periods from the preview', () => {
    const { page, root, raise, settle } = open('mixed');
    raise();
    settle();
    expect(page.result()?.periods.map((c) => [c.startDate, c.before, c.after])).toEqual([
      ['2026-07-01', 5800, 6000],
      ['2026-08-01', 5000, 5000],
      ['2026-11-01', 5800, 6000],
      ['2026-12-01', 5800, 6000],
    ]);
    expect(root.textContent).toContain('手動調整過，予以保留');
    expect(root.textContent).toContain('其後有 2 期已收款，維持不變');
    expect(root.textContent).toContain('$69,400');
  });

  it('waits for the preview before reading the current amounts and enabling save', () => {
    const { api, page, button, settle, raise, data } = open();
    const first = new Subject<LeasePreview>();
    const second = new Subject<LeaseDetails>();
    api.previewRentAdjustment.mockReturnValueOnce(first);
    api.getLease.mockReturnValueOnce(second);
    raise();
    settle();
    expect(api.getLease).toHaveBeenCalledOnce();
    first.next(data.preview());
    first.complete();
    settle();
    expect(api.getLease).toHaveBeenCalledTimes(2);
    expect(button().disabled).toBe(true);
    page.save();
    expect(api.adjustRent).not.toHaveBeenCalled();
    const current = adjustmentData().lease;
    current.charges[6].amountDue = 5750;
    second.next(current);
    second.complete();
    settle();
    expect(page.result()?.periods[0].before).toBe(5750);
    expect(button().disabled).toBe(false);
  });

  it('invalidates immediately and ignores a previous answer after editing', () => {
    const { page, api, button, settle, raise, data } = open();
    settle();
    const pending = new Subject<LeasePreview>();
    api.previewRentAdjustment.mockReturnValueOnce(pending);
    raise();
    expect(button().disabled).toBe(true);
    page.save();
    expect(api.adjustRent).not.toHaveBeenCalled();
    settle();
    page.fields.monthlyRent.setValue(6200);
    settle();
    pending.next(data.preview());
    expect(page.result()?.periods[0].after).toBe(6200);
    page.fields.monthlyRent.setValue(-1);
    page.checks.blur('monthlyRent');
    settle();
    expect(page.fields.monthlyRent.hasError('contract')).toBe(true);
    expect(button().disabled).toBe(true);
  });

  it('sends the token and returns to the same room with the selected start date', () => {
    const { api, page, data, button, raise, settle, success, navigate, root } = open();
    raise();
    settle();
    expect(root.textContent).not.toContain('期已收款');
    button().click();
    expect(api.adjustRent).toHaveBeenCalledWith(
      id,
      { fromChargeId: data.lease.charges[6].id, monthlyRent: 6000, previewToken: 'verified' },
      { 'Idempotency-Key': expect.any(String) },
    );
    expect(success).toHaveBeenCalledWith('已調整月租金為 $6,000，自 2026-07-01 起');
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { room: data.lease.room.id, lease: id, tab: 'lease', view: 'all' },
    });
    expect(page.canLeave('/workbench')).toBe(true);
  });

  it('keeps the selected period after refusal and saves with a fresh preview', () => {
    const { api, page, button, raise, settle, reject, data } = open();
    raise();
    settle();
    const input = page.form.getRawValue();
    api.adjustRent.mockReturnValueOnce(reject(409, outdated));
    api.previewRentAdjustment.mockReturnValueOnce(of({ ...data.preview(), previewToken: 'fresh' }));
    button().click();
    expect(page.submission.formErrors()).toContain(outdated);
    expect(page.result()).toBeUndefined();
    settle();
    expect(page.form.getRawValue()).toEqual(input);
    expect(api.getLease).toHaveBeenCalledTimes(3);
    button().click();
    expect(api.adjustRent).toHaveBeenLastCalledWith(
      id,
      { ...input, previewToken: 'fresh' },
      expect.anything(),
    );
  });

  it('clears a stale period without resetting rent and requires reselection', () => {
    const { api, page, root, button, raise, settle, reject } = open();
    raise();
    settle();
    api.adjustRent.mockReturnValueOnce(reject(409, outdated));
    const current = adjustmentData().lease;
    current.charges[6].allowedActions = [];
    api.getLease.mockReturnValue(of(current));
    const message = '此期別已有收款或已變更，請重新選擇';
    api.previewRentAdjustment.mockReturnValueOnce(reject(409, message, 'fromChargeId'));
    button().click();
    settle();
    expect(root.textContent).toContain(outdated);
    expect(page.fields.fromChargeId.getError('server')).toEqual([message]);
    expect(page.form.getRawValue()).toEqual({ fromChargeId: '', monthlyRent: 6000 });
    expect(button().disabled).toBe(true);
    page.fields.fromChargeId.setValue(current.charges[7].id);
    settle();
    expect(api.previewRentAdjustment).toHaveBeenLastCalledWith(id, {
      fromChargeId: current.charges[7].id,
      monthlyRent: 6000,
    });
    expect(button().disabled).toBe(false);
  });

  it('requires reselection when the period becomes unavailable after a successful preview', () => {
    const { api, data, page, root, raise, button, settle } = open();
    const current = adjustmentData().lease;
    current.charges[6].allowedActions = [];
    api.getLease.mockReturnValueOnce(of(current));
    raise();
    settle();
    settle();
    expect(api.previewRentAdjustment).toHaveBeenCalledOnce();
    expect(api.previewRentAdjustment).toHaveBeenCalledWith(id, {
      fromChargeId: data.lease.charges[6].id,
      monthlyRent: 6000,
    });
    expect(api.getLease).toHaveBeenCalledTimes(2);
    expect(page.form.getRawValue()).toEqual({ fromChargeId: '', monthlyRent: 6000 });
    const field = root.querySelector('nz-select')!.closest('nz-form-item');
    expect(field?.querySelector('app-field-errors')?.textContent).toContain(
      '此期別已有收款或已變更，請重新選擇',
    );
    expect(page.result()).toBeUndefined();
    expect(button().disabled).toBe(true);
  });

  it('keeps the inputs and shows the lease rejection even when no periods remain', () => {
    const { api, page, root, raise, button, settle, reject } = open();
    raise();
    const input = page.form.getRawValue();
    api.previewRentAdjustment.mockReturnValueOnce(
      reject(409, '此租約已作廢', undefined, 'leasing.lease_already_voided'),
    );
    api.getLease.mockReturnValueOnce(of({ ...withoutPeriods(), status: 'voided' }));
    settle();
    expect(api.getLease).toHaveBeenCalledTimes(2);
    expect(page.form.getRawValue()).toEqual(input);
    expect(page.fields.fromChargeId.hasError('server')).toBe(false);
    expect(root.querySelector('app-rent-comparison-panel')?.textContent).toContain('此租約已作廢');
    expect(root.textContent).not.toContain('此期別已有收款或已變更，請重新選擇');
    expect(button().disabled).toBe(true);
  });

  it('shows a pristine rent rejection only in the comparison panel', () => {
    const { api, page, root, button, settle, reject } = open();
    api.previewRentAdjustment.mockReturnValueOnce(reject(422, '月租金沒有變更', 'monthlyRent'));
    settle();
    expect(page.fields.monthlyRent.pristine).toBe(true);
    expect(page.fields.monthlyRent.touched).toBe(false);
    expect(page.fields.monthlyRent.hasError('server')).toBe(false);
    expect(root.querySelector('form')?.textContent).not.toContain('月租金沒有變更');
    expect(root.querySelector('app-rent-comparison-panel')?.textContent).toContain(
      '月租金沒有變更',
    );
    expect(button().disabled).toBe(true);
  });

  it('shows backend rent errors and retries on edit', () => {
    const { api, page, button, raise, settle, reject, rent } = open();
    raise();
    rent().value = '5800';
    rent().dispatchEvent(new Event('input'));
    api.previewRentAdjustment.mockReturnValueOnce(reject(422, '月租金沒有變更', 'monthlyRent'));
    settle();
    expect(page.fields.monthlyRent.getError('server')).toEqual(['月租金沒有變更']);
    expect(button().disabled).toBe(true);
    raise();
    settle();
    expect(button().disabled).toBe(false);
  });

  for (const method of ['previewRentAdjustment', 'getLease'] as const) {
    it('keeps input and retries after a comparison failure in ' + method, () => {
      const { api, root, button, rent, raise, settle, reject } = open();
      api[method].mockReturnValueOnce(reject(500, '無法讀取對照'));
      settle();
      expect(root.querySelector('app-rent-comparison-panel')?.textContent).toContain(
        '無法讀取對照',
      );
      expect(rent().value).toBe('5800');
      expect(button().disabled).toBe(true);
      raise();
      settle();
      expect(button().disabled).toBe(false);
    });
  }

  it('warns for unsaved edits and retains the room on the return link', () => {
    const { page, root, raise, data } = open();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    expect(page.canLeave('/workbench')).toBe(true);
    raise();
    expect(page.canLeave('/workbench')).toBe(false);
    expect(page.canLeave('/login')).toBe(true);
    expect(confirm).toHaveBeenCalledOnce();
    expect(root.querySelector('form a')?.getAttribute('href')).toContain(
      'room=' + data.lease.room.id,
    );
  });

  for (const retry of [false, true]) {
    it('warns on unload after 401 only for an unresolved resend: ' + retry, () => {
      const { page, api, root, raise, settle, button, reject } = open();
      raise();
      settle();
      if (retry) {
        api.adjustRent.mockReturnValueOnce(reject(500, '無法確認'));
        button().click();
        settle();
        expect(page.form.disabled).toBe(true);
        expect(root.textContent).toContain(
          '租約可能已變更，請以相同內容重新送出，或回到工作台確認。',
        );
        vi.spyOn(window, 'confirm').mockReturnValue(false);
        expect(page.canLeave('/workbench')).toBe(false);
      }
      api.adjustRent.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 401 })));
      if (retry) {
        root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
        expect(api.adjustRent.mock.calls[1]).toEqual(api.adjustRent.mock.calls[0]);
      } else button().click();
      const event = new Event('beforeunload', { cancelable: true });
      page.beforeUnload(event as BeforeUnloadEvent);
      expect(event.defaultPrevented).toBe(retry);
      expect(page.submission.outcomeUnknown()).toBe(retry);
      expect(api.previewRentAdjustment).toHaveBeenCalledOnce();
    });
  }

  for (const key of ['missing', 'error', 'forbidden']) {
    it('hides the form for ' + key, () => {
      const { root, page } = open(key);
      expect(root.querySelector('form')).toBeNull();
      expect(page.state().kind).toBe(key === 'missing' ? 'notFound' : key);
    });
  }
});
