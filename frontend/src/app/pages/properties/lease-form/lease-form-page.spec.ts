import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { zhTW } from 'date-fns/locale/zh-TW';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import type { RentPreview } from '../../../api/generated/client/model';
import { DateInput } from '../../../templates/date-input/date-input';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { LeaseFormPage } from './lease-form-page';
import { LeaseSource } from './lease.walkthrough';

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

  function open(room = '1') {
    vi.spyOn(TestBed.inject(ActivatedRoute), 'queryParamMap', 'get').mockReturnValue(
      of(convertToParamMap({ room })),
    );
    const preview = vi.spyOn(TestBed.inject(LeaseSource), 'preview');
    const fixture = TestBed.createComponent(LeaseFormPage);
    const root: HTMLElement = fixture.nativeElement;
    const page = fixture.componentInstance;
    function render(ms = 0) {
      vi.advanceTimersByTime(ms);
      fixture.detectChanges();
      return root.textContent;
    }
    render();
    function fill(selector: string, value: string) {
      const input = root.querySelector<HTMLInputElement>(selector)!;
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      render();
    }
    return { fixture, root, page, preview, render, fill };
  }

  it('shows a single form with two shared calendar inputs, a static tenant and deposit and inert save', () => {
    const { fixture, root, preview, render } = open();
    const debug = fixture.debugElement;
    expect(debug.query(By.directive(PageFrame)).componentInstance.width()).toBe('formWithResult');
    expect(debug.queryAll(By.directive(GridItem)).map((el) => el.componentInstance.span())).toEqual(
      [16, 8],
    );
    expect(debug.queryAll(By.directive(DateInput))).toHaveLength(2);
    expect(root.querySelector('h1')?.textContent).toBe('新增租約');
    expect(root.textContent).toContain('和安大樓 A01');
    expect(root.querySelectorAll('form')).toHaveLength(1);
    expect(root.querySelectorAll('input:disabled')).toHaveLength(2);
    expect(root.textContent).toContain('房客');
    expect(root.textContent).toContain('押金');
    render(300);
    root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    render(300);
    expect(preview).toHaveBeenCalledTimes(1);
    expect(root.querySelector('form a')?.getAttribute('href')).toContain('/workbench');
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
    expect(preview).toHaveBeenCalledWith('1', {
      startDate: '2024-02-29',
      endDate: '2027-03-01',
      cycle: 'monthly',
      monthlyRent: 5800,
    });
  });

  it('uses the last of several leases and the sole price', () => {
    const { page, root } = open('3');
    expect(root.textContent).toContain('目前房客 王小明 的租約至 2027-12-26');
    expect(page.fields.startDate.value).toBe('2027-12-27');
    expect(root.querySelectorAll('[nz-radio]')).toHaveLength(1);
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
    const { page, root, render, fill } = open();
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
    expect(root.querySelector('#' + name)?.closest('nz-form-item')?.textContent).toContain(message);
    expect(preview).not.toHaveBeenCalled();
  });

  it('maps both errors and retries after correction', () => {
    const { page, fill, render, root } = open('2');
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
  });

  it.each([
    ['2027-01-26', 1],
    ['2027-12-26', 12],
    ['2029-12-26', 36],
    ['2046-12-26', 240],
  ])('renders through %s', (end, count) => {
    const { fill, render } = open();
    fill('#endDate', end);
    expect(render(300)).toContain('共 ' + count + ' 期');
  });

  it('adds one partial day after a full year', () => {
    const { fill, render, root } = open();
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
    fill('#monthlyRent', '5400');
    expect(panel(300)).toContain('$64,800');
  });
});
