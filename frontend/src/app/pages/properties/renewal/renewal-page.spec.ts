import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { NzMessageService } from 'ng-zorro-antd/message';
import { of, throwError, Subject } from 'rxjs';
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { LeasingService } from '../../../api/generated/client';
import type { LeasePreview, PreviewRenewalParams } from '../../../api/generated/client/model';
import {
  renewalData,
  id,
  overlap,
  blocked,
  failure,
} from '../../../../../e2e/ui-shots/renewal-data';
import { RenewalPage } from './renewal-page';

describe('RenewalPage', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  function open(key = 'normal', forbidden = false, data = renewalData(key)) {
    let failed = false;
    function reject(status: number, title: string, field?: string) {
      return throwError(
        () =>
          new HttpErrorResponse({
            status,
            headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
            error: {
              type: 'about:blank',
              status,
              title,
              code: 'leasing.lease_change_outdated',
              operationRefused: true,
              errors: field
                ? [{ field, message: title, code: 'leasing.lease_period_overlap' }]
                : undefined,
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
      getRoom: vi.fn(() => (key === 'room-error' ? reject(500, '無法讀取房間') : of(data.room))),
      previewRenewal: vi.fn((_id: string, params: PreviewRenewalParams) => {
        if (key === 'overlap' && params.endDate === '2027-12-31')
          return reject(409, overlap, 'endDate');
        if (key === 'failure' && !failed) {
          failed = true;
          return reject(500, failure);
        }
        return of(data.preview(params.endDate, params.monthlyRent));
      }),
      renewLease: vi.fn(() => {
        const outcome = data.save();
        if (outcome === 'blocked') return reject(409, blocked);
        if (outcome === 'unknown') return reject(500, '無法確認');
        return of(data.preview('2027-12-31', 6000));
      }),
    };
    const success = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: LeasingService, useValue: api },
        provideNzDateFnsAdapter({ locale: zhTW }),
        { provide: NzMessageService, useValue: { success } },
        {
          provide: ActivatedRoute,
          useValue: {
            routeConfig: { path: ':id' },
            url: of([{ path: id }]),
            snapshot: { data: { forbidden } },
          },
        },
      ],
    });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(RenewalPage);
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
    return { api, data, page, root, button, rent, raise, settle, success, navigate };
  }

  it('defaults to another year and the last monthly rent', () => {
    const { page, root, button, settle } = open();
    expect(root.textContent).toContain('和安大樓 A05 王小明');
    expect(root.textContent).toContain('目前租期 2026-01-01 至 2026-12-31');
    expect(root.textContent).toContain('房間定價 $5,800');
    expect(page.form.getRawValue()).toEqual({ endDate: '2027-12-31', monthlyRent: 5800 });
    expect(button().disabled).toBe(true);
    settle();
    expect(button().disabled).toBe(false);
    expect(page.result()?.periods).toHaveLength(12);
    expect(root.textContent).toContain('$139,200');
  });

  it.each([
    ['2026-01-01', '2026-12-31', '2027-12-31'],
    ['2026-03-01', '2027-02-28', '2028-02-29'],
    ['2026-01-31', '2027-01-30', '2028-01-30'],
    ['2026-01-31', '2027-02-27', '2028-02-28'],
    ['2026-01-01', '2026-03-11', '2027-03-11'],
    ['2026-01-29', '2026-03-11', '2027-03-11'],
    ['2026-01-31', '2026-04-15', '2027-04-15'],
    ['2026-01-29', '2026-03-29', '2027-03-29'],
  ])('renews %s through %s to %s by default', (startDate, endDate, expected) => {
    const data = renewalData('normal');
    Object.assign(data.lease, { startDate, endDate });
    const { page, api, settle } = open('normal', false, data);
    expect(page.fields.endDate.value).toBe(expected);
    settle();
    expect(api.previewRenewal).toHaveBeenCalledWith(id, { endDate: expected, monthlyRent: 5800 });
  });

  it('defaults to the last rent when the first period costs less', () => {
    const data = renewalData('normal');
    const rents = data.lease.charges.filter((c) => c.kind === 'rent');
    rents.at(-1)!.monthlyRent = 6000;
    expect(rents[0].monthlyRent).toBe(5800);
    const { page } = open('normal', false, data);
    expect(page.fields.monthlyRent.value).toBe(6000);
  });

  it('marks the unpaid March replacement only when the preview fills the period', () => {
    const { api, data, page, root, settle } = open('merge');
    expect(data.lease.charges.at(-1)).toMatchObject({
      startDate: '2026-03-01',
      endDate: '2026-03-11',
      receivedAmount: 0,
    });
    for (const [endDate, amountDue, merged] of [
      ['2026-03-20', 3867, false],
      ['2026-03-31', 5800, true],
    ] as const) {
      const preview = data.preview(endDate, 5800);
      preview.newPeriods = [{ ...preview.newPeriods[0], endDate, amountDue, merged }];
      preview.totalAmount = 11600 + amountDue;
      api.previewRenewal.mockReturnValueOnce(of(preview));
      page.fields.endDate.setValue(endDate);
      settle();
      expect(page.result()?.periods[0]).toMatchObject({ startDate: '2026-03-01', endDate });
      expect(root.textContent?.includes('併為完整一期')).toBe(merged);
    }
  });

  it('warns on refresh or close while the renewal outcome is unknown', () => {
    const { page, button, settle } = open('unknown');
    settle();
    expect(page.form.pristine).toBe(true);
    expect(page.submission.outcomeUnknown()).toBe(false);
    const beforeSave = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(beforeSave);
    expect(beforeSave.defaultPrevented).toBe(false);

    button().click();
    settle();
    const event = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
  });

  it('debounces changes and prevents stale saves including Enter', () => {
    const { page, button, raise, settle, navigate } = open();
    settle();
    raise();
    expect(button().disabled).toBe(true);
    page.save();
    expect(navigate).not.toHaveBeenCalled();
    settle();
    expect(page.result()?.periods[0]).toMatchObject({ startDate: '2027-01-01', after: 6000 });
    expect(page.result()?.totalAmount).toBe(141600);
    page.fields.monthlyRent.setValue(-1);
    page.checks.blur('monthlyRent');
    settle();
    expect(page.fields.monthlyRent.hasError('contract')).toBe(true);
    expect(page.result()).toBeUndefined();
    expect(button().disabled).toBe(true);
  });

  it('keeps the paid part and raises rent from April', () => {
    const { page, raise, settle } = open('paid');
    raise();
    settle();
    expect(page.result()?.periods[0]).toEqual({
      startDate: '2026-03-12',
      endDate: '2026-03-31',
      before: null,
      after: 3677,
      note: '補足本期，依原租金',
    });
    expect(page.result()?.periods[1]).toMatchObject({ startDate: '2026-04-01', after: 6000 });
  });

  it('shows overlap on the date and enables saving after correction', () => {
    const { page, button, settle } = open('overlap');
    settle();
    expect(page.fields.endDate.getError('server')[0]).toContain('下一份租約');
    expect(button().disabled).toBe(true);
    page.fields.endDate.setValue('2027-06-30');
    settle();
    expect(button().disabled).toBe(false);
    expect(page.result()?.periods).toHaveLength(6);
  });

  it('returns to the same room and lease tab with a dated toast', () => {
    const { button, settle, raise, success, navigate, page, data } = open();
    raise();
    settle();
    button().click();
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { room: data.room.id, lease: id, tab: 'lease' },
    });
    expect(success).toHaveBeenCalledWith('已續約至 2027-12-31');
    expect(page.canLeave('/workbench')).toBe(true);
  });

  it('retains input and refreshes the comparison after a blocked save', () => {
    const { page, button, settle, raise, rent, success, api } = open('blocked');
    raise();
    settle();
    expect(page.result()?.periods[0].before).toBe(2000);
    button().click();
    expect(page.submission.formErrors()[0]).toContain('已有新的收款');
    expect(page.loading()).toBe(true);
    settle();
    expect(rent().value).toBe('6000');
    expect(page.result()?.periods[0].after).toBe(3677);
    expect(api.getLease).toHaveBeenCalledTimes(3);
    expect(success).not.toHaveBeenCalled();
    button().click();
    expect(api.renewLease.mock.calls[1]).not.toEqual(api.renewLease.mock.calls[0]);
    const [rejected, retry] = vi.mocked(TestBed.inject(LeasingService).renewLease).mock.calls;
    expect(retry[2]['Idempotency-Key']).not.toBe(rejected[2]['Idempotency-Key']);
    expect(api.renewLease).toHaveBeenLastCalledWith(
      id,
      { endDate: '2027-03-11', monthlyRent: 6000, previewToken: 'updated' },
      { 'Idempotency-Key': expect.any(String) },
    );
    expect(success).toHaveBeenCalledOnce();
  });

  it('retries a failed comparison on edit', () => {
    const { root, button, settle, raise, rent } = open('failure');
    settle();
    expect(root.querySelector('app-rent-comparison-panel')?.textContent).toContain('無法讀取對照');
    expect(rent().value).toBe('5800');
    expect(button().disabled).toBe(true);
    raise();
    settle();
    expect(button().disabled).toBe(false);
  });

  it('locks and resends the same body and key after an unclear result', () => {
    const { page, root, settle, raise, button, success, api } = open('unknown');
    const send = api.renewLease;
    raise();
    settle();
    button().click();
    settle();
    expect(page.form.disabled).toBe(true);
    expect(root.textContent).toContain('租約可能已變更，請以相同內容重新送出，或回到工作台確認。');
    expect(success).not.toHaveBeenCalled();
    root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
    expect(send).toHaveBeenCalledTimes(2);
    expect(send).toHaveBeenCalledWith(
      id,
      { endDate: '2027-12-31', monthlyRent: 6000, previewToken: 'initial' },
      { 'Idempotency-Key': expect.any(String) },
    );
    expect(send.mock.calls[1]).toEqual(send.mock.calls[0]);
    expect(success).toHaveBeenCalledOnce();
  });

  it('shows a new manual adjustment on the next preview', () => {
    const { api, root, raise, settle } = open('merge');
    const original = renewalData('merge').lease;
    delete original.charges[2].adjustedAt;
    original.charges[2].amountDue = 2123;
    api.getLease.mockReturnValueOnce(of(original));
    settle();
    expect(root.textContent).not.toContain('原手動調整');
    raise();
    settle();
    expect(root.textContent).toContain('原手動調整為 $2,000，不保留');
  });

  it('keeps renewal usable without a room price', () => {
    const { root, button, settle } = open('room-error');
    settle();
    expect(root.textContent).toContain('房間定價 —');
    expect(button().disabled).toBe(false);
  });

  it('discards a late response after a rent edit', () => {
    const { api, data, page, settle, raise, button } = open();
    const pending = new Subject<LeasePreview>();
    api.previewRenewal.mockReturnValueOnce(pending);
    settle();
    expect(button().disabled).toBe(true);
    raise();
    settle();
    pending.next(data.preview('2027-12-31', 5800));
    pending.complete();
    expect(page.result()?.totalAmount).toBe(141600);
    expect(api.previewRenewal).toHaveBeenLastCalledWith(id, {
      endDate: '2027-12-31',
      monthlyRent: 6000,
    });
  });

  it('does not block the full-page login redirect on a 401', () => {
    const { api, page, raise, settle, button } = open();
    api.renewLease.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 401 })));
    raise();
    settle();
    button().click();
    const event = new Event('beforeunload', { cancelable: true });
    page.beforeUnload(event as BeforeUnloadEvent);
    expect(event.defaultPrevented).toBe(false);
    expect(page.submission.outcomeUnknown()).toBe(false);
    expect(api.previewRenewal).toHaveBeenCalledOnce();
  });

  it('warns on leaving edits but allows session expiry', () => {
    const { page, raise } = open();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    expect(page.canLeave('/workbench')).toBe(true);
    raise();
    expect(page.canLeave('/workbench')).toBe(false);
    expect(page.canLeave('/login')).toBe(true);
    expect(confirm).toHaveBeenCalledOnce();
  });

  for (const id of ['missing', 'error', 'forbidden']) {
    it('hides the form for ' + id, () => {
      const { root, page } = open(id, id === 'forbidden');
      expect(root.querySelector('form')).toBeNull();
      expect(page.loading()).toBe(false);
      expect(page.state().kind).toBe(id === 'missing' ? 'notFound' : id);
    });
  }

  it('reads the lease only after receiving the renewal preview', () => {
    const { api, settle, data, button } = open();
    const pending = new Subject<LeasePreview>();
    api.previewRenewal.mockReturnValueOnce(pending);
    settle();
    expect(api.getLease).toHaveBeenCalledOnce();
    pending.next(data.preview('2027-12-31', 5800));
    pending.complete();
    settle();
    expect(api.getLease).toHaveBeenCalledTimes(2);
    expect(button().disabled).toBe(false);
  });
});
