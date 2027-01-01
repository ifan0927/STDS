import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, convertToParamMap, provideRouter } from '@angular/router';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { NzMessageService } from 'ng-zorro-antd/message';
import { of } from 'rxjs';
import { RenewalPage } from './renewal-page';

describe('RenewalPage', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  function open(id = 'normal', forbidden = false) {
    const success = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideNzDateFnsAdapter({ locale: zhTW }),
        { provide: NzMessageService, useValue: { success } },
        {
          provide: ActivatedRoute,
          useValue: {
            paramMap: of(convertToParamMap({ id })),
            snapshot: { data: { forbidden }, queryParams: { room: 'room-id' } },
          },
        },
      ],
    });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(RenewalPage);
    const page = fixture.componentInstance;
    const root: HTMLElement = fixture.nativeElement;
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
    return { page, root, button, rent, raise, settle, success, navigate };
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
    const { button, settle, raise, success, navigate, page } = open();
    raise();
    settle();
    button().click();
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { room: 'room-id', lease: 'normal', tab: 'lease' },
    });
    expect(success).toHaveBeenCalledWith('已續約至 2027-12-31');
    expect(page.canLeave('/workbench')).toBe(true);
  });

  it('retains input and refreshes the comparison after a blocked save', () => {
    const { page, button, settle, raise, rent, success } = open('blocked');
    raise();
    settle();
    expect(page.result()?.periods[0].before).toBe(2000);
    button().click();
    expect(page.submission.formErrors()[0]).toContain('已有新的收款');
    expect(page.loading()).toBe(true);
    settle();
    expect(rent().value).toBe('6000');
    expect(page.result()?.periods[0].after).toBe(3677);
    expect(success).not.toHaveBeenCalled();
    button().click();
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
    const { page, root, settle, raise, button, success } = open('unknown');
    const send = vi.spyOn(page.lease(), 'save');
    raise();
    settle();
    button().click();
    settle();
    expect(page.form.disabled).toBe(true);
    expect(root.textContent).toContain('租約可能已變更，請以相同內容重新送出，或回到工作台確認。');
    expect(success).not.toHaveBeenCalled();
    root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
    expect(send).toHaveBeenCalledTimes(2);
    expect(send.mock.calls[1]).toEqual(send.mock.calls[0]);
    expect(success).toHaveBeenCalledOnce();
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
});
