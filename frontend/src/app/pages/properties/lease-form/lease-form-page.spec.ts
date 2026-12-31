import { CreateReminder } from '../../../core/create-reminder';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CustomerField } from '../../../lease-fields/customer-field';
import { RecordSelect } from '../../../templates/record-select/record-select';
import type { Party } from '../../../api/generated/client/model';
import { customer } from '../../../../../e2e/ui-shots/lease-data';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { zhTW } from 'date-fns/locale/zh-TW';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, Router, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import type { FieldError, RentPreview } from '../../../api/generated/client/model';
import { DateInput } from '../../../templates/date-input/date-input';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { LeaseFormPage } from './lease-form-page';
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { LeasingService } from '../../../api/generated/client';
import { beforeStart, leaseData, roomId, result } from '../../../../../e2e/ui-shots/lease-data';

function rejected(end: FieldError) {
  const errors = [
    end,
    {
      field: 'monthlyRent',
      message: '每期應繳必須是整數元，請調整月租金',
      code: 'leasing.lease_due_not_whole',
    },
  ];
  return throwError(
    () =>
      new HttpErrorResponse({
        status: 422,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
        error: {
          type: 'about:blank',
          status: 422,
          title: end.message,
          code: end.code,
          errors,
        },
      }),
  );
}

describe('LeaseFormPage', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-26T16:00:00Z'));
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideNzDateFnsAdapter({ locale: zhTW })],
    });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function open(room = '1', status = 200) {
    const data = leaseData(room);
    const preview = vi.fn(() => of(result(12, 69600)));
    const api = {
      findPartyByIdentity: () => throwError(() => new HttpErrorResponse({ status: 404 })),
      getParty: vi.fn(() => of(customer)),
      listParties: vi.fn(() => of({ items: [customer], total: 1 })),
      createLease: vi.fn(),
      getRoom: vi.fn(() =>
        status === 200 ? of(data.room) : throwError(() => new HttpErrorResponse({ status })),
      ),
      getProperty: vi.fn(() => of(data.property)),
      listWorkbenchRows: vi.fn(() => of(data.rows)),
      previewRentPeriods: preview,
    };

    TestBed.overrideProvider(LeasingService, { useValue: api });
    vi.spyOn(TestBed.inject(ActivatedRoute), 'queryParamMap', 'get').mockReturnValue(
      of(convertToParamMap(room ? { room: roomId } : {})),
    );
    const fixture = TestBed.createComponent(LeaseFormPage);
    const root: HTMLElement = fixture.nativeElement;
    const page = fixture.componentInstance;
    function render(ms = 0) {
      vi.advanceTimersByTime(ms);
      fixture.detectChanges();
      return root.textContent;
    }
    render();
    if (room) expect(api.getRoom).toHaveBeenCalledWith(roomId);
    else expect(api.getRoom).not.toHaveBeenCalled();
    if (room && status === 200) {
      expect(api.getProperty).toHaveBeenCalledWith(data.room.propertyId);
      expect(api.listWorkbenchRows).toHaveBeenCalledWith(expect.objectContaining({ roomId }));
    }
    function fill(selector: string, value: string) {
      const input = root.querySelector<HTMLInputElement>(selector)!;
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      render();
    }
    return { fixture, root, page, preview, render, fill, api };
  }

  it.each([
    ['', 200, '請先從工作台選擇房間'],
    ['1', 404, '找不到此房間'],
    ['4', 200, '此房間已停用，不能新增租約'],
    ['5', 200, '此物業已結束代管，不能新增租約'],
    ['6', 200, '此房間尚無繳法定價，請先編輯房間'],
    ['1', 500, '系統發生錯誤，請稍後再試。'],
    ['1', 0, '無法連線到伺服器，請確認網路後再試一次。'],
  ] as const)('blocks the form for room %s and response %i: %s', (room, status, reason) => {
    const { root } = open(room, status);
    expect(root.querySelector('form')).toBeNull();
    expect(root.textContent).toContain(reason);
    expect(root.querySelector('a[href="/workbench"]')?.textContent).toContain('返回工作台');
    if (room === '6') {
      expect(
        root.querySelector(`a[href="/workbench/rooms/${roomId}/edit"]`)?.textContent,
      ).toContain('編輯房間');
    }
  });

  it('shows the count and total once above the period headings', () => {
    const { root, render } = open();
    render(300);
    const headings = root.querySelectorAll('app-grid-item:last-child app-panel strong');
    expect(Array.from(headings, (el) => el.textContent.trim())).toEqual([
      '共 12 期',
      '$69,600',
      '期別',
      '應繳',
    ]);
  });

  it('shows a single form with four shared calendar inputs, deposit, tenant and save', () => {
    const { fixture, root, preview, render } = open();
    const debug = fixture.debugElement;
    expect(debug.query(By.directive(PageFrame)).componentInstance.width()).toBe('formWithResult');
    expect(debug.queryAll(By.directive(GridItem)).map((el) => el.componentInstance.span())).toEqual(
      [16, 8],
    );
    expect(debug.queryAll(By.directive(DateInput))).toHaveLength(4);
    expect(root.querySelector('h1')?.textContent).toBe('新增租約');
    expect(root.textContent).toContain('和安大樓 A01');
    expect(root.querySelectorAll('form')).toHaveLength(1);
    expect(root.querySelectorAll('input:disabled')).toHaveLength(0);
    expect(root.textContent).toContain('房客');
    expect(root.textContent).toContain('押金');
    render(300);
    root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    render(300);
    expect(preview).toHaveBeenCalledTimes(1);
    expect(root.querySelector('form a')?.getAttribute('href')).toContain('/workbench');
  });

  it('marks all fourteen required labels with asterisks', () => {
    const { root } = open();
    expect(root.querySelectorAll('form .ant-form-item-required')).toHaveLength(14);
    expect(root.textContent).not.toContain('（必填）');
  });

  it('uses Taiwan today, accepts past dates and keeps an edited end', () => {
    const { fill, page, preview, render } = open();
    const { startDate, endDate } = page.fields;
    expect(startDate.value).toBe('2026-12-27');
    expect(endDate.value).toBe('2027-12-26');
    fill('#startDate', '2027-02-28');
    expect(endDate.value).toBe('2028-02-27');
    fill('#endDate', '2027-03-01');
    fill('#startDate', '2024-02-29');
    render(300);
    expect(preview).toHaveBeenCalledWith(roomId, {
      startDate: '2024-02-29',
      endDate: '2027-03-01',
      cycle: 'monthly',
      monthlyRent: 5800,
    });
  });

  it('uses the last of several leases and the sole price', () => {
    const { page, root } = open('3');
    expect(root.textContent).toContain('最後一份租約：王小明，至 2027-12-26');
    expect(page.fields.startDate.value).toBe('2027-12-27');
    expect(page.fields.endDate.value).toBe('2028-12-26');
    expect(root.querySelectorAll('[formControlName=cycle] [nz-radio]')).toHaveLength(1);
    expect(page.fields.cycle.value).toBe('monthly');
  });

  it.each([
    ['1', '年繳月繳', 'monthly'],
    ['2', '年繳半年繳季繳月繳', 'monthly'],
    ['7', '年繳半年繳季繳', 'annual'],
  ])('preserves price order and selects the default for %s', (id, labels, selected) => {
    const { page, root } = open(id);
    expect(root.querySelector('nz-radio-group')?.textContent.replace(/\s/g, '')).toBe(labels);
    expect(page.fields.cycle.value).toBe(selected);
  });

  it('updates untouched rent only and displays fixed billing months', () => {
    const { page, root, render, fill, preview } = open();
    preview
      .mockReturnValueOnce(of(result(1, 60500, undefined, false, true)))
      .mockReturnValueOnce(of(result(12, 60000)));
    expect(root.textContent).toContain('房間定價 $5,800');
    page.fields.cycle.setValue('annual');
    expect(render(300)).toContain('每期收 11 個月租金');
    expect(root.textContent).toContain('$60,500');
    expect(page.fields.monthlyRent.value).toBe(5500);
    fill('#monthlyRent', '5000');
    page.fields.cycle.setValue('monthly');
    expect(render(300)).toContain('每期收 1 個月租金');
    expect(page.fields.monthlyRent.value).toBe(5000);
    expect(root.textContent).toContain('$60,000');
  });

  it.each([
    ['startDate', '', '請填寫起租日'],
    ['endDate', '', '請填寫到期日'],
    ['monthlyRent', '', '請填寫月租金'],
    ['monthlyRent', '0', '不可小於 1'],
    ['monthlyRent', '-1', '不可小於 1'],
    ['monthlyRent', '1.5', '格式不正確'],
  ])('does not send invalid %s (%s)', (name, value, message) => {
    const { fill, render, preview, root } = open();
    fill('#' + name, value);
    expect(render(300)).toContain('填妥租期與月租金後顯示');
    expect(root.textContent).not.toContain(message);
    root.querySelector('#' + name)!.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    if (!value) {
      expect(render()).not.toContain(message);
      root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
      expect(document.activeElement).toBe(root.querySelector('#' + name));
    }
    render();
    expect(root.querySelector('#' + name)?.closest('nz-form-item')?.textContent).toContain(message);
    expect(preview).not.toHaveBeenCalled();
    fill('#' + name, name === 'monthlyRent' ? '5800' : '2026-12-27');
    expect(render()).not.toContain(message);
    if (!value) {
      fill('#' + name, '');
      expect(render()).toContain(message);
    }
  });

  it.each(['startDate', 'endDate'])('waits for blur before showing malformed %s', (name) => {
    const { fill, root, render, preview } = open();
    fill('#' + name, '2026-12-');
    expect(render(300)).not.toContain('格式不正確');
    expect(preview).not.toHaveBeenCalled();
    root.querySelector('#' + name)!.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    expect(render()).toContain('格式不正確');
    fill('#' + name, '2026-12-27');
    expect(render()).not.toContain('格式不正確');
  });

  it('maps both errors and retries after correction', () => {
    const { page, fill, render, root, preview } = open('2');
    preview
      .mockReturnValueOnce(rejected(beforeStart))
      .mockReturnValueOnce(
        rejected({ field: 'endDate', message: '租期最長 20 年', code: 'leasing.lease_too_long' }),
      )
      .mockReturnValueOnce(of(result(2, 60500)));
    page.fields.cycle.setValue('semiannual');
    fill('#monthlyRent', '5501');
    fill('#endDate', '2026-12-26');
    render(300);
    expect(root.querySelector('#endDate')?.closest('nz-form-item')?.textContent).toContain(
      '到期日不可早於起租日',
    );
    expect(root.querySelector('#monthlyRent')?.closest('nz-form-item')?.textContent).toContain(
      '每期應繳必須是整數元',
    );
    fill('#endDate', '2046-12-27');
    expect(render(300)).toContain('租期最長 20 年');
    fill('#endDate', '2027-12-26');
    fill('#monthlyRent', '5500');
    expect(render(300)).toContain('共 2 期');
    expect(root.textContent).not.toContain('租期最長 20 年');
    expect(root.textContent).not.toContain('每期應繳必須是整數元');
  });

  it.each([
    ['2027-01-26', 1],
    ['2027-12-26', 12],
    ['2029-12-26', 36],
    ['2046-12-26', 240],
  ])('renders through %s', (end, count) => {
    const { fill, render, preview } = open();
    preview.mockReturnValueOnce(of(result(count, count * 5800)));
    fill('#endDate', end);
    expect(render(300)).toContain('共 ' + count + ' 期');
  });

  it('adds one partial day after a full year', () => {
    const { fill, render, root, preview } = open();
    preview.mockReturnValueOnce(of(result(13, 69793, undefined, true)));
    fill('#endDate', '2027-12-27');
    expect(render(300)).toContain('共 13 期');
    expect(root.textContent).toContain('不滿一期');
    expect(root.textContent).toContain('$69,793');
  });

  it('debounces, rejects late replies and keeps the titled panel read-only in every state', () => {
    const { fill, preview, render, root } = open();
    function panel(ms: number) {
      render(ms);
      const right = root.querySelector('app-grid-item:last-child app-panel')!;
      expect(right.querySelector('.ant-card-head-title')?.textContent).toContain('各期應繳預覽');
      expect(right.querySelector('button,input,form,select,textarea,nz-form-control')).toBeNull();
      return right.textContent;
    }
    fill('#monthlyRent', '');
    expect(panel(300)).toContain('填妥租期與月租金後顯示');
    fill('#monthlyRent', '5800');
    render(299);
    expect(preview).not.toHaveBeenCalled();
    expect(panel(1)).toContain('$69,600');
    const late = new Subject<RentPreview>();
    preview.mockReturnValueOnce(late);
    fill('#monthlyRent', '5100');
    expect(panel(300)).toContain('載入中');
    expect(panel(0)).toContain('$69,600');
    const period = {
      startDate: '2026-12-27',
      endDate: '2027-12-26',
      dueDate: '2026-12-27',
      partial: true,
      amountDue: 123,
    };
    const reply = { periods: [period], totalAmount: 456, allowedActions: [], billingHalfMonths: 2 };
    preview.mockReturnValueOnce(of(reply));
    fill('#monthlyRent', '5200');
    render(300);
    late.next({ ...reply, totalAmount: 999 });
    expect(panel(0)).toContain('$456');
    expect(panel(0)).toContain('共 1 期');
    expect(panel(0)).toContain('$123');
    expect(panel(0)).toContain('不滿一期');
    preview.mockReturnValueOnce(throwError(() => new Error()));
    fill('#monthlyRent', '5300');
    expect(panel(300)).toContain('系統發生錯誤');
    expect(panel(0)).not.toContain('$');
    preview.mockReturnValueOnce(of(result(12, 64800)));
    fill('#monthlyRent', '5400');
    expect(panel(300)).toContain('$64,800');
  });

  it.each([
    ['2029-01-03', '2029-01-03'],
    ['2027-12-27', '2027-12-27'],
    ['2027-12-26', '2027-12-27'],
    ['2027-12-01', '2027-12-27'],
  ])(
    'starts after the last lease or on Taipei today (%s), whichever is later',
    (today, expected) => {
      vi.setSystemTime(new Date(today + 'T00:00:00+08:00'));
      expect(open('3').page.fields.startDate.value).toBe(expected);
    },
  );

  it('shows only the ended property reason for an inactive room', () => {
    const data = leaseData('4');
    data.property.status = 'ended';
    TestBed.overrideProvider(LeasingService, {
      useValue: {
        getRoom: () => of(data.room),
        getProperty: () => of(data.property),
        listWorkbenchRows: () => of(data.rows),
      },
    });
    vi.spyOn(TestBed.inject(ActivatedRoute), 'queryParamMap', 'get').mockReturnValue(
      of(convertToParamMap({ room: roomId })),
    );
    const fixture = TestBed.createComponent(LeaseFormPage);
    fixture.detectChanges();
    const root: HTMLElement = fixture.nativeElement;
    expect(root.textContent).toContain('此物業已結束代管，不能新增租約');
    expect(root.textContent).not.toContain('已停用');
    expect(root.querySelector('form')).toBeNull();
  });

  it.each([
    ['#startDate', '2026-12-'],
    ['#endDate', 'bad'],
    ['#monthlyRent', '1.5'],
  ])('clears a successful preview for malformed %s', (selector, value) => {
    const { render, fill, preview } = open();
    expect(render(300)).toContain('$69,600');
    fill(selector, value);
    expect(render()).not.toContain('$69,600');
    expect(render(300)).toContain('填妥租期與月租金後顯示');
    expect(preview).toHaveBeenCalledTimes(1);
  });

  const amount = '[id="deposit.amount"]';
  const date = '[id="deposit.receipt.receivedDate"]';

  function save(root: HTMLElement) {
    root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
  }

  function choose(root: HTMLElement, label: string) {
    const radio = Array.from(
      root.querySelectorAll<HTMLElement>('app-deposit-fields [nz-radio]'),
    ).find((el) => el.textContent.trim() === label)!;
    radio.querySelector('input')!.click();
  }

  it('defaults to received by transfer at twice the rent and marks every visible label', () => {
    const { page, root } = open();
    expect(page.form.get('deposit.amount')?.value).toBe(11600);
    expect(page.form.get('deposit.receipt.method')?.value).toBe('transfer');
    expect(page.form.get('deposit.receipt.receivedDate')?.value).toBe('2026-12-27');
    expect(
      Array.from(root.querySelectorAll('app-deposit-fields input:checked'), (el) =>
        el.closest('[nz-radio]')?.textContent.trim(),
      ),
    ).toEqual(['已收', '匯款']);
    expect(
      Array.from(root.querySelectorAll('app-deposit-fields .ant-form-item-required'), (el) =>
        el.textContent.trim(),
      ),
    ).toEqual(['押金（元）', '押金狀態', '押金收款方式', '押金收款日期']);
  });

  it('tracks rent and price changes until the amount is edited', () => {
    const { page, fill, root, render } = open();
    const input = root.querySelector<HTMLInputElement>(amount)!;
    page.fields.cycle.setValue('annual');
    render();
    expect(input.value).toBe('11000');
    fill('#monthlyRent', '5400');
    expect(input.value).toBe('10800');
    fill(amount, '0');
    fill('#monthlyRent', '5300');
    expect(input.value).toBe('0');
  });

  it('caps the default receipt at Taipei today and preserves an edited date', () => {
    const { fill, page } = open('3');
    const input = page.form.get('deposit.receipt.receivedDate')!;
    expect(input.value).toBe('2026-12-27');
    fill('#startDate', '2026-11-10');
    expect(input.value).toBe('2026-11-10');
    fill('#startDate', '2027-01-01');
    expect(input.value).toBe('2026-12-27');
    fill(date, '2026-12-01');
    fill('#startDate', '2026-11-11');
    expect(input.value).toBe('2026-12-01');
  });

  it('omits an unpaid receipt, skips its checks and restores edits without previewing', () => {
    const { root, page, render, fill, preview } = open();
    render(300);
    choose(root, '現金');
    fill(date, '');
    choose(root, '未收');
    expect(render()).toContain('押金狀態');
    expect(root.textContent).not.toContain('押金收款方式');
    expect(root.querySelector(date)).toBeNull();
    expect(page.form.value.deposit).toEqual({ amount: 11600 });
    save(root);
    expect(render()).not.toContain('請填寫押金收款日期');
    expect(page.form.get('deposit.receipt.receivedDate')?.errors).toBeNull();
    choose(root, '已收');
    render();
    expect(root.querySelector<HTMLInputElement>(date)?.value).toBe('');
    expect(
      root.querySelector('#receiptMethod input:checked')?.closest('[nz-radio]')?.textContent.trim(),
    ).toBe('現金');
    render(300);
    expect(preview).toHaveBeenCalledTimes(1);
  });

  it('hides all receipt fields at zero and restores them at positive amounts', () => {
    const { fill, root, page, preview, render } = open();
    render(300);
    fill(date, '2026-12-28');
    fill(amount, '0');
    save(root);
    expect(render()).not.toContain('押金狀態');
    expect(root.textContent).not.toContain('押金收款');
    expect(root.textContent).not.toContain('不可晚於今天');
    expect(page.form.value.deposit).toEqual({ amount: 0 });
    expect(page.form.get('deposit')!.valid).toBe(true);
    fill(amount, '500');
    expect(root.textContent).toContain('押金狀態');
    expect(root.textContent).toContain('押金收款方式');
    expect(page.form.get('deposit.receipt.receivedDate')?.value).toBe('2026-12-28');
    save(root);
    expect(render(300)).toContain('收款日期不可晚於今天');
    expect(document.activeElement).toBe(root.querySelector(date));
    expect(preview).toHaveBeenCalledTimes(1);
  });

  it.each([
    [amount, '-1', '押金不可小於 0'],
    [amount, '1.5', '押金格式不正確'],
    [amount, '2147483648', '押金不可大於 2147483647'],
    [date, '2026-12-', '押金收款日期格式不正確'],
    [date, '2026-12-28', '收款日期不可晚於今天'],
  ])('checks %s with %s only on blur', (selector, value, message) => {
    const { root, fill, render } = open();
    fill(selector, value);
    expect(render()).not.toContain(message);
    root.querySelector(selector)!.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    expect(render()).toContain(message);
    fill(selector, selector === amount ? '1' : '2026-12-27');
    expect(render()).not.toContain(message);
  });

  it.each([
    [amount, '請填寫押金'],
    [date, '請填寫押金收款日期'],
  ])('shows all errors on save and focuses the first before %s', (selector, message) => {
    const { root, fill, render } = open();
    fill('#endDate', '');
    fill('#monthlyRent', '1.5');
    fill(selector, '');
    expect(render()).not.toContain(message);
    save(root);
    expect(render()).toContain('請填寫到期日');
    expect(root.textContent).toContain('月租金格式不正確');
    expect(root.textContent).toContain(message);
    expect(document.activeElement).toBe(root.querySelector('#endDate'));
    fill('#endDate', '2027-12-26');
    fill('#monthlyRent', '5800');
    save(root);
    expect(document.activeElement).toBe(root.querySelector(selector));
  });

  it.each(['', '-5800', '1.5'])(
    'keeps the untouched deposit while rent is invalid (%s)',
    (value) => {
      const { fill, root, render, page } = open();
      fill('#monthlyRent', value);
      expect(page.deposit.amount.value).toBe(11600);
      expect(root.querySelector(date)).not.toBeNull();
      save(root);
      expect(render()).not.toContain('押金不可小於 0');
      expect(document.activeElement).toBe(root.querySelector('#monthlyRent'));
      fill('#monthlyRent', '6000');
      expect(page.deposit.amount.value).toBe(12000);
    },
  );

  it('focuses the preview error on end date before an empty deposit', () => {
    const { fill, root, render, preview } = open();
    preview.mockReturnValueOnce(rejected(beforeStart));
    fill('#endDate', '2026-12-26');
    expect(render(300)).toContain('到期日不可早於起租日');
    fill(amount, '');
    save(root);
    expect(render()).toContain('請填寫押金');
    expect(root.querySelector('#endDate')?.closest('nz-form-item')?.textContent).toContain(
      '到期日不可早於起租日',
    );
    expect(document.activeElement).toBe(root.querySelector('#endDate'));
  });

  it('focuses the invalid deposit amount before the missing receipt date', () => {
    const { fill, root, render } = open();
    fill(amount, '1.5');
    fill(date, '');
    save(root);
    expect(render()).toContain('押金格式不正確');
    expect(root.textContent).toContain('請填寫押金收款日期');
    expect(document.activeElement).toBe(root.querySelector(amount));
  });

  function switchSource(view: ReturnType<typeof open>, source: 'new' | 'existing') {
    view.root.querySelector<HTMLInputElement>(`[nzValue="${source}"] input`)!.click();
    view.render();
  }

  function existingCustomer() {
    const view = open();
    switchSource(view, 'existing');
    return view;
  }

  function withCustomer() {
    const view = existingCustomer();
    view.render(300);
    const field = view.fixture.debugElement.query(By.directive(CustomerField));
    const component: CustomerField = field.componentInstance;
    const select: RecordSelect = field.query(By.directive(RecordSelect)).componentInstance;
    function choose(party: Party) {
      view.api.getParty.mockReturnValueOnce(of(party));
      component.customerId.setValue(party.id);
      view.render(300);
    }
    return { ...view, component, select, choose };
  }

  it.each(['林欣怡', '0912'])('searches parties by %s with landlord option labels', (q) => {
    const { select, api } = withCustomer();
    const received = vi.fn();
    select.search()(q, 20).subscribe(received);
    expect(api.listParties).toHaveBeenCalledWith({ q, page: 1, pageSize: 20 });
    expect(received).toHaveBeenCalledWith({
      items: [
        { id: customer.id, primary: customer.name, secondary: '個人，0912-345-678（共 2 筆）' },
      ],
      hasMore: false,
    });
  });

  it('shows phones and masked ID without recalculating', () => {
    const { root, choose, api, render, preview } = withCustomer();
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    api.createLease.mockReturnValue(of({ roomId, id: 'new' }));
    choose(customer);
    expect(api.getParty).toHaveBeenCalledWith(customer.id);
    expect(root.querySelector('app-customer-field')?.textContent).toContain(
      '電話 0912-345-678、02-2345-6789，證號 A12*****89',
    );
    save(root);
    expect(render(300)).not.toContain('請選擇客戶');
    expect(preview).toHaveBeenCalledTimes(1);
    expect(api.createLease).toHaveBeenCalledTimes(1);
    expect(api.createLease.mock.calls[0][0].tenantId).toBe(customer.id);
  });

  it.each([
    ['電話', [], customer.identityDisplay],
    ['證號', customer.phones, undefined],
    ['電話與證號', [], undefined],
  ] as const)(
    'blocks missing %s in the customer field and links to editing',
    (missing, phones, identityDisplay) => {
      const { root, choose, component } = withCustomer();
      choose({ ...customer, phones: [...phones], identityDisplay });
      expect(component.validate(false)).toBe(false);
      const field = root.querySelector('app-customer-field')!;
      expect(field.textContent).toContain(`此客戶沒有${missing}，請先補上客戶資料`);
      const link = field.querySelector('a')!;
      expect(link.textContent).toContain('補上客戶資料（開新分頁）');
      expect(link.target).toBe('_blank');
      expect(link.getAttribute('href')).toBe('/parties/' + customer.id + '/edit');
      save(root);
      expect(document.activeElement).toBe(field.querySelector('#customerId'));
    },
  );

  it('reloads on return and clears the error without changing other fields', () => {
    const { api, choose, root, render, fill, component, page } = withCustomer();
    fill('#monthlyRent', '6000');
    fill(amount, '11000');
    choose({ ...customer, phones: [] });
    expect(root.textContent).toContain('此客戶沒有電話');
    const previous = page.form.getRawValue();
    document.dispatchEvent(new Event('visibilitychange'));
    expect(render(300)).not.toContain('此客戶沒有電話');
    expect(root.textContent).toContain('0912-345-678');
    expect(api.getParty).toHaveBeenCalledTimes(2);
    expect(api.getParty).toHaveBeenLastCalledWith(customer.id);
    expect(component.validate(false)).toBe(true);
    expect(page.form.getRawValue()).toEqual(previous);
  });

  it('does not reload the selected customer when the tab is hidden', () => {
    const { api, choose, render } = withCustomer();
    choose(customer);
    expect(api.getParty).toHaveBeenCalledTimes(1);
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    try {
      document.dispatchEvent(new Event('visibilitychange'));
      render(300);
      expect(api.getParty).toHaveBeenCalledTimes(1);
    } finally {
      visibility.mockRestore();
    }
  });

  it('returns without a lookup or required error when no customer is selected', () => {
    const { api, render } = withCustomer();
    expect(document.visibilityState).toBe('visible');
    document.dispatchEvent(new Event('visibilitychange'));
    expect(render(300)).not.toContain('請選擇客戶');
    expect(api.getParty).not.toHaveBeenCalled();
  });

  it('clears the missing data error when switching to a complete customer', () => {
    const { choose, root, component } = withCustomer();
    const field = root.querySelector('app-customer-field')!;
    choose({ ...customer, phones: [] });
    expect(field.textContent).toContain('此客戶沒有電話，請先補上客戶資料');
    expect(component.validate(false)).toBe(false);

    choose({
      ...customer,
      id: '0193f0a0-0000-7000-8000-000000000004',
      name: '陳美玲',
      phones: ['0987-654-321'],
      identityDisplay: 'B23*****90',
    });
    expect(field.textContent).not.toContain('請先補上客戶資料');
    expect(field.querySelector('a')).toBeNull();
    expect(field.textContent).toContain('電話 0987-654-321，證號 B23*****90');
    expect(component.validate(false)).toBe(true);
  });

  it('allows a selected customer after a failed lookup and ignores a stale response', () => {
    const { api, component, render } = withCustomer();
    const slow = new Subject<Party>();
    api.getParty.mockReturnValueOnce(slow).mockReturnValueOnce(throwError(() => new Error()));
    component.customerId.setValue('previous');
    component.customerId.setValue(customer.id);
    slow.next({ ...customer, id: 'previous', phones: [] });
    expect(render()).not.toContain('請先補上客戶資料');
    expect(component.validate(false)).toBe(true);
  });

  it('shows lease, deposit and customer errors together and focuses in screen order', () => {
    const { root, fill, render, api } = withCustomer();
    fill('#endDate', '');
    fill(amount, '');
    expect(render()).not.toContain('請選擇客戶');
    save(root);
    expect(render()).toContain('請填寫到期日');
    expect(root.textContent).toContain('請填寫押金');
    expect(root.textContent).toContain('請選擇客戶');
    expect(document.activeElement).toBe(root.querySelector('#endDate'));
    fill('#endDate', '2027-12-26');
    save(root);
    expect(document.activeElement).toBe(root.querySelector(amount));
    fill(amount, '0');
    save(root);
    expect(document.activeElement).toBe(root.querySelector('#customerId'));
    expect(api.createLease).not.toHaveBeenCalled();
  });

  function ready() {
    const view = withCustomer();
    view.choose(customer);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const saved = { id: 'new', roomId };
    view.api.createLease.mockReturnValue(of(saved));
    return { ...view, navigate, success, saved };
  }

  function refusal(status: number, ...errors: FieldError[]) {
    return throwError(
      () =>
        new HttpErrorResponse({
          status,
          headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
          error: {
            type: 'about:blank',
            status,
            code: errors[0].code,
            title: errors[0].message,
            errors,
            operationRefused: true,
          },
        }),
    );
  }

  const overlap = {
    field: 'startDate',
    code: 'leasing.lease_period_overlap',
    message: '此房間在這段期間已有租約',
  };
  const unknown = {
    field: 'tenantId',
    code: 'leasing.lease_tenant_unknown',
    message: '找不到此客戶，請重新選擇',
  };
  const changed = {
    field: 'billingHalfMonths',
    code: 'leasing.lease_billing_months_changed',
    message: '此房間的計費月數已變更，請重新確認租金',
  };
  const removed = {
    field: 'cycle',
    code: 'leasing.lease_cycle_not_priced',
    message: '此繳法沒有定價',
  };

  it('returns from due to the newly saved lease without a view filter', () => {
    const { root, navigate, saved } = ready();
    TestBed.inject(ActivatedRoute).snapshot.queryParams = {
      property: 'building',
      view: 'due',
      lease: 'old',
    };
    save(root);
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property: 'building', room: saved.roomId, lease: saved.id, view: undefined },
    });
  });

  it.each(['vacant', 'all', 'expiring'])(
    'saves displayed terms and returns from %s to the new lease',
    (view) => {
      const { api, root, page, fill, navigate, success } = ready();
      TestBed.inject(ActivatedRoute).snapshot.queryParams = {
        property: 'building',
        view,
        tab: 'room',
        lease: 'old',
      };
      page.fields.cycle.setValue('annual');
      fill('#monthlyRent', '6100');
      expect(root.textContent).toContain('每期收 11 個月租金');
      save(root);
      expect(api.createLease).toHaveBeenCalledWith(
        {
          roomId,
          tenantId: customer.id,
          cycle: 'annual',
          monthlyRent: 6100,
          billingHalfMonths: 22,
          startDate: '2026-12-27',
          endDate: '2027-12-26',
          deposit: { amount: 12200, receipt: { method: 'transfer', receivedDate: '2026-12-27' } },
        },
        { 'Idempotency-Key': expect.any(String) },
      );
      expect(success).toHaveBeenCalledWith('已新增租約');
      expect(navigate).toHaveBeenCalledWith(['/workbench'], {
        queryParams: {
          room: roomId,
          lease: 'new',
          property: 'building',
          view: view === 'vacant' ? 'all' : view,
        },
      });
    },
  );

  it.each([0, 1000])('keeps hidden receipt disabled after rejection for deposit %i', (value) => {
    const { api, root, page, fill, render } = ready();
    fill(date, '');
    fill(amount, String(value));
    if (value) choose(root, '未收');
    render();
    api.createLease.mockReturnValueOnce(refusal(409, overlap));
    save(root);
    render();
    expect(page.deposit.receipt.disabled).toBe(true);
    expect(root.querySelector(date)).toBeNull();
    fill('#startDate', '2027-01-01');
    save(root);
    expect(api.createLease).toHaveBeenCalledTimes(2);
    for (const [body] of api.createLease.mock.calls)
      expect(body.deposit).toStrictEqual({ amount: value });
    expect(api.createLease.mock.calls[0][1]).not.toEqual(api.createLease.mock.calls[1][1]);
  });

  it.each([
    [422, 'roomId', 'leasing.lease_room_unknown', null],
    [409, 'roomId', 'leasing.lease_property_ended', null],
    [409, 'roomId', 'leasing.lease_room_inactive', null],
    [422, 'tenantId', 'platform.invalid_request', '#customerId'],
    [422, 'tenantId', unknown.code, '#customerId'],
    [422, 'tenantId', 'leasing.lease_tenant_phone_required', '#customerId'],
    [422, 'tenantId', 'leasing.lease_tenant_identity_required', '#customerId'],
    [409, 'billingHalfMonths', changed.code, null],
    [409, 'cycle', removed.code, null],
    [409, 'startDate', overlap.code, '#startDate'],
    [422, 'endDate', 'leasing.lease_end_before_start', '#endDate'],
    [422, 'endDate', 'leasing.lease_too_long', '#endDate'],
    [422, 'monthlyRent', 'leasing.lease_due_not_whole', '#monthlyRent'],
    [422, 'monthlyRent', 'leasing.lease_due_zero', '#monthlyRent'],
    [422, 'deposit.receipt', 'leasing.deposit_receipt_not_expected', null],
    [422, 'deposit.receipt.receivedDate', 'leasing.receipt_date_in_future', date],
    [422, 'deposit.amount', 'platform.invalid_request', amount],
    [422, 'deposit.receipt.method', 'platform.invalid_request', '#receiptMethod'],
  ] as const)('maps %i %s %s to its visible message', (status, field, code, selector) => {
    const { root, api, render } = ready();
    const message = '後端訊息 ' + code;
    const pending = new Subject();
    api.createLease.mockReturnValueOnce(pending);
    save(root);
    render();
    refusal(status, { field, code, message }).subscribe(pending);
    render();
    render();
    const alert = root.querySelector('nz-alert');
    if (selector) {
      expect(root.querySelector(selector)?.closest('nz-form-control')?.textContent).toContain(
        message,
      );
      expect(alert).toBeNull();
    } else expect(alert?.textContent).toContain(message);
  });

  it.each(['phone', 'identity'])(
    'rechecks a rejected tenant after editing %s in another tab',
    (field) => {
      const { root, api, render, page } = ready();
      const code = 'leasing.lease_tenant_' + field + '_required';
      const pending = new Subject();
      api.createLease.mockReturnValueOnce(pending);
      save(root);
      render();
      refusal(422, { field: 'tenantId', code, message: '請先補上客戶資料' }).subscribe(pending);
      render();
      expect(page.fields.tenantId.hasError('server')).toBe(true);
      const link = root.querySelector<HTMLAnchorElement>('app-customer-field a')!;
      expect(link.getAttribute('href')).toBe('/parties/' + customer.id + '/edit');
      expect(link.target).toBe('_blank');
      if (field === 'identity') {
        api.getParty.mockReturnValueOnce(of({ ...customer, identityDisplay: undefined }));
        document.dispatchEvent(new Event('visibilitychange'));
        expect(render()).toContain('此客戶沒有證號');
        expect(page.fields.tenantId.hasError('missing')).toBe(true);
      }
      document.dispatchEvent(new Event('visibilitychange'));
      render();
      expect(page.fields.tenantId.valid).toBe(true);
      expect(root.querySelector('app-customer-field a')).toBeNull();
      save(root);
      expect(api.createLease).toHaveBeenCalledTimes(2);
      expect(api.createLease.mock.calls[1][0].tenantId).toBe(customer.id);
    },
  );

  it('discards repricing for a room replaced before the cancellation effect', () => {
    const { root, api, page, render } = ready();
    const pending = new Subject<ReturnType<typeof leaseData>['room']>();
    api.getRoom.mockReturnValueOnce(pending);
    api.createLease.mockReturnValueOnce(refusal(409, changed));
    save(root);
    const current = { ...page.source.room()!, id: 'another-room' };
    page.source.room.set(current);
    pending.next(leaseData('7').room);
    render();
    expect(page.source.room()).toBe(current);
    expect(page.fields.cycle.value).toBe('monthly');
  });

  it('focuses the first visible error even when tenant comes first in a 422', async () => {
    const { root, api, render } = ready();
    const pending = new Subject();
    api.createLease.mockReturnValueOnce(pending);
    save(root);
    render();
    refusal(422, unknown, overlap, {
      field: 'deposit.receipt',
      code: 'leasing.deposit_receipt_not_expected',
      message: unknown.message,
    }).subscribe(pending);
    render();
    render();
    await Promise.resolve();
    expect(root.querySelector('app-customer-field')?.textContent).toContain(unknown.message);
    expect(root.querySelector('nz-alert')?.textContent).toContain(unknown.message);
    expect(root.querySelector('#startDate')?.closest('nz-form-control')?.textContent).toContain(
      overlap.message,
    );
    expect(document.activeElement).toBe(root.querySelector('#startDate'));
  });

  it.each([
    [changed, 'annual', 'annual', 10],
    [removed, 'annual', 'monthly', 1],
    [removed, 'monthly', 'annual', 10],
  ] as const)('reloads pricing for %o from %s to %s', (error, original, expected, months) => {
    const { api, root, render, page, preview, fill } = ready();
    page.fields.cycle.setValue(original);
    fill('#monthlyRent', '6500');
    render(300);
    const { room } = leaseData('2');
    room.rents = room.rents
      .filter((r) => error === changed || r.cycle !== original)
      .map((r) => (r.cycle === 'annual' ? { ...r, billingHalfMonths: 20 } : r));
    api.getRoom.mockReturnValueOnce(of(room));
    const pending = new Subject();
    api.createLease.mockReturnValueOnce(pending);
    preview.mockReturnValueOnce(of(result(2, 13000)));
    save(root);
    render();
    refusal(422, unknown, error).subscribe(pending);
    render(300);
    render();
    expect(api.getRoom).toHaveBeenCalledTimes(2);
    expect(root.querySelector('nz-alert')?.textContent).toContain(error.message);
    expect(root.querySelector('app-customer-field')?.textContent).toContain(unknown.message);
    expect(page.fields.cycle.value).toBe(expected);
    expect(root.textContent).toContain('每期收 ' + months + ' 個月租金');
    expect(preview).toHaveBeenLastCalledWith(
      roomId,
      expect.objectContaining({ monthlyRent: 6500, cycle: expected }),
    );
    expect(root.textContent).toContain('$13,000');
    expect(api.createLease).toHaveBeenCalledTimes(1);
  });

  it.each([201, 401])(
    'locks every control through double submit and unknown outcome, then resends (%i)',
    async (status) => {
      const { root, page, api, render, navigate } = ready();
      const reminder = TestBed.inject(CreateReminder);
      const remember = vi.spyOn(reminder, 'remember');
      const pending = new Subject();
      api.createLease.mockReturnValueOnce(pending);
      function locked() {
        expect(page.form.disabled).toBe(true);
        expect(page.deposit.received.disabled).toBe(true);
        expect(page.fields.tenantId.disabled).toBe(true);
        expect(page.deposit.receipt.disabled).toBe(true);
        expect(root.querySelector('form input:enabled')).toBeNull();
      }
      save(root);
      save(root);
      render();
      await Promise.resolve();
      render();
      locked();
      pending.error(new HttpErrorResponse({ status: 0 }));
      render();
      await Promise.resolve();
      render();
      locked();
      expect(root.textContent).toContain('無法確認是否已新增');
      expect(root.querySelector('button[type=submit]')).toBeNull();
      expect(api.createLease).toHaveBeenCalledTimes(1);
      if (status === 401)
        api.createLease.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status })));
      const resend = root.querySelector<HTMLButtonElement>('nz-alert button')!;
      expect(resend.textContent).toContain('重新送出');
      resend.click();
      expect(api.createLease.mock.calls[1]).toEqual(api.createLease.mock.calls[0]);
      if (status === 401) {
        expect(remember).toHaveBeenCalledWith(
          { name: '新增租約', listName: '物業工作台', list: '/workbench' },
          expect.any(String),
        );
        expect(navigate).not.toHaveBeenCalled();
      } else expect(navigate).toHaveBeenCalledOnce();
    },
  );

  it('supports keyboard entry from start date through customer selection and form submission', () => {
    const { root, render, fill, api } = existingCustomer();
    const form = root.querySelector('form')!;
    const order = [
      '#startDate',
      '#endDate',
      '[formControlName=cycle] input:checked',
      '#monthlyRent',
      amount,
      'app-deposit-fields nz-radio-group input:checked',
      '#receiptMethod input:checked',
      date,
      '#customerId',
      'button[type=submit]',
    ];
    const controls = order.map((selector) => form.querySelector<HTMLElement>(selector)!);
    for (const [i, control] of controls.entries()) {
      expect(control.tabIndex).toBe(0);
      if (i)
        expect(
          controls[i - 1].compareDocumentPosition(control) & Node.DOCUMENT_POSITION_FOLLOWING,
        ).toBeTruthy();
    }
    controls[0].focus();
    fill('#startDate', '2026-12-01');
    fill('#monthlyRent', '6000');
    const input = form.querySelector<HTMLInputElement>('#customerId')!;
    input.focus();
    function press(key: string, keyCode: number) {
      const target = document.activeElement!;
      const allowed = target.dispatchEvent(
        new KeyboardEvent('keydown', { key, keyCode, bubbles: true, cancelable: true }),
      );
      // jsdom does not activate a focused button on an uncancelled Enter.
      if (allowed && key === 'Enter' && target instanceof HTMLButtonElement) target.click();
      render();
    }
    press('ArrowDown', 40);
    press('Enter', 13);
    const submit = form.querySelector<HTMLButtonElement>('button[type=submit]')!;
    submit.focus();
    expect(document.activeElement).toBe(submit);
    api.createLease.mockReturnValue(new Subject());
    expect(api.createLease).not.toHaveBeenCalled();
    press('Enter', 13);
    expect(api.createLease).toHaveBeenCalledTimes(1);
    expect(api.createLease).toHaveBeenCalledWith(
      expect.objectContaining({
        startDate: '2026-12-01',
        monthlyRent: 6000,
        tenantId: customer.id,
      }),
      expect.anything(),
    );
  });

  const identity = 'A123456789';
  function fillNew(view: ReturnType<typeof open>) {
    view.fill('#name', '陳明文');
    view.fill('#identityNumber', identity);
    view.fill('#phones-0', '0912-345-678');
  }

  it('LEASE-036 defaults to a new person and shows all required and format errors together', () => {
    const { root, page, fill, render, api } = open();
    expect(root.querySelector('[nzValue=new] input:checked')).not.toBeNull();
    expect(root.querySelector('app-party-fields')).not.toBeNull();
    expect(page.fields.newTenant.controls.identityType.value).toBe('national_id');
    expect(root.textContent).toContain('身分證字號');
    expect(root.querySelector('nz-option[nzValue=""]')).toBeNull();
    fill('#name', '林'.repeat(51));
    fill('#identityNumber', '　');
    fill('#phones-0', ' ');
    fill('#birthDate', '2099-01-01');
    save(root);
    expect(render()).toContain('名稱最多 50 字');
    expect(root.textContent).toContain('請填寫證號');
    expect(root.textContent).toContain('請填寫電話');
    expect(root.textContent).toContain('生日不可晚於今天');
    expect(document.activeElement).toBe(root.querySelector('#name'));
    expect(api.createLease).not.toHaveBeenCalled();
  });

  it('LEASE-036 restores new data, skips an incomplete selection and submits up to five phones', () => {
    const view = open();
    const { root, page, render, api } = view;
    fillNew(view);
    const add = () =>
      Array.from(root.querySelectorAll('button')).find(
        (button) => button.textContent.trim() === '新增電話',
      )!;
    for (let i = 1; i < 5; i++) {
      add().click();
      render();
    }
    expect(add().disabled).toBe(true);
    page.tenant.party.phones.setValue(['0912', '　', '02-777', ' ', '0912']);
    switchSource(view, 'existing');
    api.getParty.mockReturnValueOnce(of({ ...customer, phones: [] }));
    page.fields.tenantId.setValue(customer.id);
    expect(render()).toContain('此客戶沒有電話');
    switchSource(view, 'new');
    expect(page.fields.tenantId.disabled).toBe(true);
    expect(root.querySelector<HTMLInputElement>('#identityNumber')?.value).toBe(identity);
    api.createLease.mockReturnValue(new Subject());
    save(root);
    const body = api.createLease.mock.calls[0][0];
    expect(body).not.toHaveProperty('tenantId');
    expect(body.newTenant).toEqual({
      name: '陳明文',
      category: 'person',
      identityType: 'national_id',
      identityNumber: identity,
      phones: ['0912', '02-777', '0912'],
    });
  });

  it.each([true, false])(
    'LEASE-036 restores selected customer and missing data link (missing %s)',
    (missing) => {
      const view = withCustomer();
      const { root, page, render, api } = view;
      view.choose(missing ? { ...customer, identityDisplay: undefined } : customer);
      switchSource(view, 'new');
      view.fill('#phones-0', '---');
      switchSource(view, 'existing');
      expect(page.fields.newTenant.disabled).toBe(true);
      expect(page.fields.tenantId.value).toBe(customer.id);
      const field = root.querySelector<HTMLElement>('app-customer-field')!;
      expect(field.hidden).toBe(false);
      expect(field.textContent).toContain('0912-345-678、02-2345-6789');
      api.createLease.mockReturnValue(new Subject());
      save(root);
      render();
      if (missing) {
        expect(field.textContent).toContain('此客戶沒有證號');
        expect(field.querySelector('a')?.getAttribute('href')).toBe(
          '/parties/' + customer.id + '/edit',
        );
        expect(api.createLease).not.toHaveBeenCalled();
      } else {
        expect(field.textContent).toContain(customer.identityDisplay);
        expect(api.createLease.mock.calls[0][0].tenantId).toBe(customer.id);
        expect(api.createLease.mock.calls[0][0]).not.toHaveProperty('newTenant');
      }
    },
  );

  it('LEASE-036 restores a missing phone found while the selection is hidden', () => {
    const view = withCustomer();
    const pending = new Subject<Party>();
    view.api.getParty.mockReturnValueOnce(pending);
    view.component.customerId.setValue(customer.id);
    switchSource(view, 'new');
    pending.next({ ...customer, phones: [] });
    switchSource(view, 'existing');
    save(view.root);
    expect(view.render()).toContain('此客戶沒有電話');
    expect(view.api.createLease).not.toHaveBeenCalled();
  });

  it('LEASE-028 restores personal fields and resets identity on each category change', () => {
    const view = open();
    const { root, page, render, api, fill } = view;
    fillNew(view);
    const controls = page.fields.newTenant.controls;
    fill('#birthDate', '2099-12-31');
    fill('#occupation', '工程師');
    fill('#registeredAddress', '松山區');
    fill('#emergencyContact', '陳小姐 0912');
    function category(value: 'company' | 'person') {
      root.querySelector<HTMLInputElement>(`[nzValue="${value}"] input`)!.click();
      render();
      expect(controls.identityNumber.value).toBe('');
    }
    category('company');
    expect(controls.identityType.value).toBe('business_id');
    for (const name of ['birthDate', 'occupation', 'registeredAddress'])
      expect(root.querySelector('#' + name)).toBeNull();
    fill('#identityNumber', '04595257');
    api.createLease.mockReturnValue(refusal(409, overlap));
    save(root);
    render();
    expect(api.createLease.mock.calls[0][0].newTenant).toEqual({
      category: 'company',
      name: '陳明文',
      identityType: 'business_id',
      identityNumber: '04595257',
      phones: ['0912-345-678'],
      emergencyContact: '陳小姐 0912',
    });
    expect(controls.birthDate.disabled).toBe(true);
    category('person');
    expect(controls.identityType.value).toBe('national_id');
    expect(controls.birthDate.value).toBe('2099-12-31');
    expect(controls.occupation.value).toBe('工程師');
    expect(controls.registeredAddress.value).toBe('松山區');
  });

  it.each(['new', 'existing'] as const)(
    'LEASE-036 keeps the inactive side disabled after refusal and resend for %s',
    (source) => {
      const view = open();
      const { root, page, api, render } = view;
      if (source === 'new') fillNew(view);
      else {
        switchSource(view, 'existing');
        page.fields.tenantId.setValue(customer.id);
        render();
      }
      const hidden = source === 'new' ? 'tenantId' : 'newTenant';
      api.createLease
        .mockReturnValueOnce(refusal(409, overlap))
        .mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 0 })))
        .mockReturnValueOnce(refusal(409, overlap))
        .mockReturnValue(new Subject());
      save(root);
      render();
      expect(page.fields[hidden].disabled).toBe(true);
      view.fill('#startDate', '2026-12-28');
      save(root);
      render();
      expect(page.tenant.source.disabled).toBe(true);
      root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
      render();
      expect(page.tenant.source.enabled).toBe(true);
      expect(page.fields[hidden].disabled).toBe(true);
      view.fill('#startDate', '2026-12-28');
      save(root);
      expect(api.createLease).toHaveBeenCalledTimes(4);
      for (const [body] of api.createLease.mock.calls) expect(body).not.toHaveProperty(hidden);
    },
  );

  it('LEASE-036 keeps the existing customer repair link after a new tenant overlap', () => {
    const view = ready();
    const { root, api, render } = view;
    const missing = {
      field: 'tenantId',
      code: 'leasing.lease_tenant_phone_required',
      message: '請先補上客戶電話',
    };
    api.createLease
      .mockReturnValueOnce(refusal(422, missing))
      .mockReturnValueOnce(refusal(409, overlap));

    function expectRepairLink() {
      const field = root.querySelector<HTMLElement>('app-customer-field')!;
      expect(field.hidden).toBe(false);
      expect(field.textContent).toContain(missing.message);
      const link = field.querySelector('a')!;
      expect(link.textContent).toContain('補上客戶資料（開新分頁）');
      expect(link.getAttribute('href')).toBe('/parties/' + customer.id + '/edit');
      expect(link.target).toBe('_blank');
    }

    save(root);
    render();
    expectRepairLink();
    switchSource(view, 'new');
    fillNew(view);
    save(root);
    expect(render()).toContain(overlap.message);
    expect(api.createLease.mock.calls[1][0].newTenant.identityNumber).toBe(identity);
    switchSource(view, 'existing');
    expectRepairLink();
  });

  it('LEASE-036 locks new tenant fields through double submit and unknown outcome until refusal', async () => {
    const view = open();
    const { root, page, api, render } = view;
    fillNew(view);
    const pending = new Subject();
    api.createLease.mockReturnValueOnce(pending).mockReturnValueOnce(refusal(409, overlap));

    async function expectLocked(locked: boolean) {
      render();
      await Promise.resolve();
      render();
      expect(page.tenant.source.disabled).toBe(locked);
      expect(page.fields.tenantId.disabled).toBe(true);
      expect(page.fields.newTenant.disabled).toBe(locked);
      for (const field of Object.values(page.fields.newTenant.controls))
        expect(field.disabled).toBe(locked);
      expect(page.tenant.party.phones.at(0).disabled).toBe(locked);
      for (const id of ['name', 'identityNumber', 'phones-0'])
        expect(root.querySelector<HTMLInputElement>('#' + id)!.disabled).toBe(locked);
    }

    save(root);
    save(root);
    await expectLocked(true);
    pending.error(new HttpErrorResponse({ status: 0 }));
    await expectLocked(true);
    expect(page.submission.outcomeUnknown()).toBe(true);
    expect(api.createLease).toHaveBeenCalledTimes(1);
    root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
    await expectLocked(false);
    expect(api.createLease.mock.calls[1]).toEqual(api.createLease.mock.calls[0]);
    expect(root.textContent).toContain(overlap.message);
  });

  it('LEASE-036 maps submitted phone rows and focuses duplicate identity first', async () => {
    const view = open();
    const { root, page, api, render } = view;
    fillNew(view);
    const phones = page.tenant.party.phones;
    phones.push([phones.createRow(), phones.createRow()]);
    phones.setValue(['0912', '', '02-6789']);
    render();
    const pending = new Subject();
    api.createLease.mockReturnValue(pending);
    save(root);
    render();
    refusal(
      409,
      { field: 'newTenant.phones[1]', message: '請確認電話', code: 'platform.invalid_request' },
      {
        field: 'newTenant.identityNumber',
        message: '此證號已有客戶',
        code: 'leasing.party_identity_taken',
      },
    ).subscribe(pending);
    render();
    render();
    await Promise.resolve();
    expect(root.querySelector('#phones-2')?.closest('nz-form-control')?.textContent).toContain(
      '請確認電話',
    );
    expect(phones.at(1).errors).toBeNull();
    const number = root.querySelector('#identityNumber')!;
    expect(number.closest('nz-form-control')?.textContent).toContain('此證號已有客戶');
    expect(document.activeElement).toBe(number);
  });

  it('LEASE-026 keeps identity out of URLs, console, storage and the resend reminder', () => {
    const writes = vi.spyOn(Storage.prototype, 'setItem');
    const logs = (['debug', 'log', 'info', 'warn', 'error'] as const).map((method) =>
      vi.spyOn(console, method),
    );
    const view = open();
    const { root, api, render } = view;
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const reminder = TestBed.inject(CreateReminder);
    reminder.restore('lease-test');
    try {
      fillNew(view);
      api.createLease
        .mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 0 })))
        .mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 401 })))
        .mockReturnValueOnce(of({ id: 'new', roomId }));
      save(root);
      render();
      const resend = root.querySelector<HTMLButtonElement>('nz-alert button')!;
      resend.click();
      render();
      expect(JSON.parse(sessionStorage.getItem('stds.unconfirmed.lease-test')!)).toEqual({
        name: '新增租約',
        listName: '物業工作台',
        list: '/workbench',
        sentAt: expect.any(String),
      });
      resend.click();
      expect(navigate).toHaveBeenCalledOnce();
      expect(api.createLease.mock.calls[2]).toEqual(api.createLease.mock.calls[0]);
      expect(
        JSON.stringify([
          location.href,
          navigate.mock.calls,
          api.previewRentPeriods.mock.calls,
          writes.mock.calls,
          localStorage,
          sessionStorage,
          ...logs.map((log) => log.mock.calls),
        ]),
      ).not.toContain(identity);
    } finally {
      reminder.dismiss();
      writes.mockRestore();
      for (const log of logs) log.mockRestore();
    }
  });
});
