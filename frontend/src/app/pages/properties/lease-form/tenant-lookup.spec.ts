import { HttpErrorResponse, HttpHeaders, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { NEVER, of, Subject, throwError } from 'rxjs';
import { customer, leaseData, result, roomId } from '../../../../../e2e/ui-shots/lease-data';
import { LeasingService } from '../../../api/generated/client';
import { LeaseFormPage } from './lease-form-page';

const url = '/api/v1/parties/find-by-identity';
const number = 'A123456789';
const match = { ...customer, name: '王小明' };

describe('New lease identity lookup', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-26T16:00:00Z'));
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideNzDateFnsAdapter({ locale: zhTW }),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    TestBed.inject(HttpTestingController).verify();
  });

  function open() {
    const http = TestBed.inject(HttpTestingController);
    const api = TestBed.inject(LeasingService);
    const data = leaseData('1');
    Object.assign(api, {
      getRoom: () => of(data.room),
      getProperty: () => of(data.property),
      listWorkbenchRows: () => of(data.rows),
      previewRentPeriods: () => of(result(12, 69600)),
    });
    const create = vi.spyOn(api, 'createLease').mockReturnValue(NEVER);
    vi.spyOn(TestBed.inject(ActivatedRoute), 'queryParamMap', 'get').mockReturnValue(
      of(convertToParamMap({ room: roomId })),
    );
    const fixture = TestBed.createComponent(LeaseFormPage);
    const root: HTMLElement = fixture.nativeElement;
    const page = fixture.componentInstance;
    function render() {
      vi.advanceTimersByTime(0);
      fixture.detectChanges();
      return root.textContent;
    }
    render();
    const input = root.querySelector<HTMLInputElement>('#identityNumber')!;
    function fill(selector: string, value: string) {
      const field = root.querySelector<HTMLInputElement>(selector)!;
      field.value = value;
      field.dispatchEvent(new Event('input', { bubbles: true }));
      render();
    }
    function type(value = number) {
      fill('#identityNumber', value);
    }
    function blur() {
      input.dispatchEvent(new Event('focusout', { bubbles: true }));
      render();
    }
    function query(value = number) {
      type(value);
      blur();
      return http.expectOne({ method: 'POST', url });
    }
    function choose() {
      render();
      input.closest('nz-form-control')!.querySelector<HTMLButtonElement>('button')!.click();
      render();
    }
    function save() {
      fill('#name', '王小明');
      fill('#phones-0', '0912-345-678');
      root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
      render();
      expect(create).toHaveBeenCalledOnce();
    }
    return { page, root, input, render, fill, type, blur, query, choose, save, http, create };
  }

  it('LEASE-026 only checks length before posting all three fields on blur', () => {
    const { type, blur, http } = open();
    for (const value of ['', '　', 'A'.repeat(41)]) {
      type(value);
      blur();
      http.expectNone(url);
    }
    type('bad');
    http.expectNone(url);
    blur();
    const request = http.expectOne({ method: 'POST', url });
    expect(request.request.body).toEqual({
      category: 'person',
      identityType: 'national_id',
      identityNumber: 'bad',
    });
    request.flush(null, { status: 422, statusText: 'Invalid' });
  });

  it('LEASE-036 selects the match under the field and preserves lease and receipt edits', () => {
    const { page, root, input, query, render, choose, fill } = open();
    fill('#startDate', '2027-02-01');
    fill('#endDate', '2028-03-31');
    fill('#monthlyRent', '8123');
    fill('[id="deposit.amount"]', '9250');
    root.querySelector<HTMLInputElement>('#receiptMethod [nzValue="cash"] input')!.click();
    fill('[id="deposit.receipt.receivedDate"]', '2026-12-23');
    const expected = {
      startDate: '2027-02-01',
      endDate: '2028-03-31',
      cycle: 'monthly',
      monthlyRent: 8123,
      deposit: { amount: 9250, receipt: { method: 'cash', receivedDate: '2026-12-23' } },
    };
    expect(page.form.getRawValue()).toMatchObject(expected);
    query().flush(match);
    render();
    expect(input.closest('nz-form-control')!.textContent.replace(/\s+/g, '')).toContain(
      '此證號已是客戶王小明，選用此客戶',
    );
    choose();
    expect(page.tenant.source.value).toBe('existing');
    expect(page.fields.tenantId.value).toBe(match.id);
    expect(root.querySelector('app-customer-field')!.textContent).toContain(match.name);
    expect(page.form.getRawValue()).toMatchObject(expected);
  });

  it('LEASE-034 shows the repair link and blocks saving a match without a phone', () => {
    const { query, choose, render, page, root, create } = open();
    query().flush({ ...match, phones: [] });
    choose();
    expect(render()).toContain('此客戶沒有電話');
    expect(root.querySelector('app-customer-field a')?.getAttribute('href')).toContain(match.id);
    page.validate();
    expect(create).not.toHaveBeenCalled();
  });

  it.each([404, 422, 500, 'pending'])('LEASE-036 no hint or save block on %s', (status) => {
    const { query, render, save, create, input, root } = open();
    const request = query();
    if (typeof status === 'number') request.flush(null, { status, statusText: 'Failure' });
    expect(render()).not.toContain('選用此客戶');
    expect(input.disabled).toBe(false);
    expect(root.querySelector<HTMLInputElement>('#name')!.disabled).toBe(false);
    save();
    expect(create.mock.calls[0][0].newTenant?.name).toBe('王小明');
    expect(create.mock.calls[0][0].newTenant?.identityNumber).toBe(number);
  });

  it('LEASE-026 keeps an unchanged match on blur before choosing it', () => {
    const { query, render, blur, http, choose, page } = open();
    query().flush(match);
    expect(render()).toContain('選用此客戶');
    blur();
    http.expectNone(url);
    choose();
    expect(page.fields.tenantId.value).toBe(match.id);
  });

  it.each(['identityNumber', 'identityType', 'category'] as const)(
    'LEASE-026 clears the hint and cancels stale requests on %s change',
    (field) => {
      const { page, query, render, http } = open();
      query().flush(match);
      expect(render()).toContain('選用此客戶');
      page.tenant.lookup.lookup(true);
      const stale = http.expectOne(url);
      page.fields.newTenant.patchValue({
        [field]: { identityNumber: 'B', identityType: 'passport', category: 'company' }[field],
      });
      expect(render()).not.toContain('選用此客戶');
      expect(stale.cancelled).toBe(true);
    },
  );

  it.each(['identityType', 'category'] as const)(
    'LEASE-026 ignores a late blur match after changing %s without a prior hint',
    (field) => {
      const { page, type, blur, render } = open();
      // Unlike a cancelled HTTP test request, this source can still emit a late response.
      const pending = new Subject<typeof match>();
      const findPartyByIdentity = vi.fn(() => pending);
      Object.assign(TestBed.inject(LeasingService), { findPartyByIdentity });
      type();
      expect(findPartyByIdentity).not.toHaveBeenCalled();
      blur();
      expect(findPartyByIdentity).toHaveBeenCalledOnce();
      expect(pending.observed).toBe(true);
      expect(render()).not.toContain('選用此客戶');

      const controls = page.fields.newTenant.controls;
      if (field === 'identityType') controls.identityType.setValue('passport');
      else controls.category.setValue('company');
      expect(pending.observed).toBe(false);
      pending.next(match);
      pending.complete();
      expect(render()).not.toContain('此證號已是客戶');
      expect(render()).not.toContain('選用此客戶');
    },
  );

  it('LEASE-026 ignores an earlier response even when the number changes back', () => {
    const { query, type, render } = open();
    const first = query();
    type('B');
    query().flush(match);
    expect(first.cancelled).toBe(true);
    expect(render()).toContain('此證號已是客戶 王小明');
  });

  it('LEASE-036 keeps the hint when returning to the same new tenant', () => {
    const { page, query, render, choose } = open();
    query().flush(match);
    render();
    page.tenant.source.setValue('existing');
    render();
    page.tenant.source.setValue('new');
    expect(render()).toContain('此證號已是客戶 王小明');
    choose();
    expect(page.fields.tenantId.value).toBe(match.id);
  });

  it('LEASE-036 repeats the lookup after a save conflict and keeps the action across source changes', () => {
    const { page, query, save, render, http, create, choose } = open();
    query().flush(null, { status: 404, statusText: 'Missing' });
    const code = 'leasing.party_identity_taken';
    const message = '此證號已有客戶';
    create.mockReturnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
            error: {
              type: 'about:blank',
              status: 409,
              title: message,
              code,
              errors: [{ field: 'newTenant.identityNumber', code, message }],
            },
          }),
      ),
    );
    save();
    const retry = http.expectOne({ method: 'POST', url });
    expect(retry.request.body.identityNumber).toBe(number);
    retry.flush(match);
    expect(render()).toContain('此證號已是客戶 王小明');
    page.tenant.source.setValue('existing');
    render();
    page.tenant.source.setValue('new');
    expect(render()).not.toContain(message);
    expect(render()).toContain('選用此客戶');
    choose();
    expect(page.fields.tenantId.value).toBe(match.id);
  });

  it('LEASE-026 keeps the full number out of request and browser URLs, storage and console', () => {
    const writes = vi.spyOn(Storage.prototype, 'setItem');
    const logs = (['debug', 'log', 'info', 'warn', 'error'] as const).map((method) =>
      vi.spyOn(console, method),
    );
    const { query, choose } = open();
    const request = query();
    expect(request.request.body.identityNumber).toBe(number);
    request.flush(match);
    choose();
    expect(
      JSON.stringify([
        request.request.urlWithParams,
        location.href,
        writes.mock.calls,
        localStorage,
        sessionStorage,
        ...logs.map((log) => log.mock.calls),
      ]),
    ).not.toContain(number);
  });
});
