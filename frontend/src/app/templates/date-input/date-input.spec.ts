import { Component, input, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { By } from '@angular/platform-browser';
import { NzDatePickerComponent } from 'ng-zorro-antd/date-picker';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { zhTW } from 'date-fns/locale/zh-TW';
import { afterToday } from '../../core/format';
import { DateInput } from './date-input';

@Component({
  imports: [DateInput, ReactiveFormsModule],
  template: `
    <form [formGroup]="form">
      <app-date-input
        fieldId="first"
        [(tooLate)]="firstTooLate"
        label="First"
        [control]="form.controls.first"
        errorTip="Invalid date"
        [latest]="{ exceeded: afterToday, message: 'Too late' }"
      />
      <app-date-input
        fieldId="second"
        label="Second"
        [control]="form.controls.second"
        [latest]="
          limitSecond() ? { exceeded: afterToday, message: 'Second limit exceeded' } : undefined
        "
        errorTip="Invalid date"
      />
    </form>
  `,
})
class TestForm {
  readonly firstTooLate = signal(false);
  readonly limitSecond = input(false);
  readonly afterToday = afterToday;
  readonly form = new FormGroup({
    first: new FormControl('2000-02-29', { nonNullable: true }),
    second: new FormControl('', { nonNullable: true }),
  });
}

describe('DateInput', () => {
  async function open(limitSecond = false, beforeRender?: (page: TestForm) => void) {
    TestBed.configureTestingModule({
      providers: [provideNzDateFnsAdapter({ locale: zhTW })],
    });
    const fixture = TestBed.createComponent(TestForm);
    fixture.componentRef.setInput('limitSecond', limitSecond);
    beforeRender?.(fixture.componentInstance);
    await fixture.whenStable();
    const root: HTMLElement = fixture.nativeElement;
    const first = root.querySelector<HTMLInputElement>('#first')!;
    const second = root.querySelector<HTMLInputElement>('#second')!;
    async function type(input: HTMLInputElement, text: string) {
      input.value = text;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
      await fixture.whenStable();
    }
    const secondPicker = fixture.debugElement
      .queryAll(By.directive(NzDatePickerComponent))[1]
      .injector.get(NzDatePickerComponent);
    const firstDate = fixture.debugElement.query(By.directive(DateInput)).injector.get(DateInput);
    return {
      fixture,
      firstDate,
      secondPicker,
      form: fixture.componentInstance.form,
      first,
      second,
      type,
    };
  }

  it('omits the required asterisk by default', async () => {
    const { first } = await open();
    expect(first.closest('nz-form-item')?.querySelector('.ant-form-item-required')).toBeNull();
  });

  it('accepts a future date without a latest date', async () => {
    const { form, second, type, secondPicker } = await open();
    expect(secondPicker.nzDisabledDate?.(new Date(2099, 0, 2))).toBe(false);
    await type(second, '2099/1/2');
    expect(form.value.second).toBe('2099-01-02');
    expect(second.value).toBe('2099-01-02');
    expect(second.closest('nz-form-item')!.textContent).toBe('Second');
  });

  it('keeps two dates and their errors independent in one form', async () => {
    const { form, first, second, type } = await open(true);
    await type(second, '20261101');
    expect(first.value).toBe('2000-02-29');
    expect(form.controls.first.pristine).toBe(true);

    await type(first, '2099-01-02');
    expect(first.closest('nz-form-item')!.textContent).toContain('Too late');
    expect(second.value).toBe('2026-11-01');
    expect(second.closest('nz-form-item')!.textContent).not.toContain('Too late');
    expect(second.closest('nz-form-item')!.textContent).toBe('Second');

    await type(second, '');
    expect(form.value).toEqual({ first: '2099-01-02', second: '' });
    expect(first.value).toBe('2099-01-02');
    expect(first.closest('nz-form-item')!.textContent).toContain('Too late');

    await type(first, '2000-02-29');
    await type(second, '2099-01-02');
    expect(second.closest('nz-form-item')!.textContent).toContain('Second limit exceeded');
    expect(first.closest('nz-form-item')!.textContent).toBe('First');
  });

  it('updates the field and calendar when the page changes the date', async () => {
    const { fixture, form, first, firstDate } = await open();
    form.patchValue({ first: '2026-11-01' });
    await fixture.whenStable();
    expect(first.value).toBe('2026-11-01');
    expect(firstDate.pickerControl.value).toEqual(new Date(2026, 10, 1));

    form.controls.first.setValue('');
    await fixture.whenStable();
    expect(first.value).toBe('');
    expect(firstDate.pickerControl.value).toBeNull();
  });

  it('keeps the final date when the page clamps a value inside valueChanges', async () => {
    const latest = '2025-12-31';
    const { fixture, form, first, firstDate } = await open(false, (page) => {
      const control = page.form.controls.first;
      control.valueChanges.subscribe((value) => {
        if (value > latest) control.setValue(latest);
      });
    });

    form.controls.first.setValue('2026-01-01');
    await fixture.whenStable();
    expect(form.controls.first.value).toBe(latest);
    expect(firstDate.pickerControl.value).toEqual(new Date(2025, 11, 31));
    expect(first.value).toBe(latest);
  });

  it('clears the bound limit error when the page sets an allowed date', async () => {
    const { fixture, form, first, firstDate, type } = await open();
    const item = first.closest('nz-form-item')!;
    await type(first, '2099-01-02');
    expect(item.textContent).toContain('Too late');
    expect(fixture.componentInstance.firstTooLate()).toBe(true);

    form.controls.first.setValue('2000-02-29');
    await fixture.whenStable();
    expect(item.textContent).not.toContain('Too late');
    expect(fixture.componentInstance.firstTooLate()).toBe(false);
    expect(first.value).toBe('2000-02-29');

    form.controls.first.setValue('2099-01-02');
    await fixture.whenStable();
    expect(fixture.componentInstance.firstTooLate()).toBe(false);
    expect(firstDate.check()).toBe(false);
    expect(fixture.componentInstance.firstTooLate()).toBe(true);
  });

  it('empties the field and calendar on reset to blank', async () => {
    const { fixture, form, first, firstDate } = await open();
    expect(firstDate.pickerControl.value).toEqual(new Date(2000, 1, 29));
    form.controls.first.reset('');
    await fixture.whenStable();
    expect(first.value).toBe('');
    expect(firstDate.pickerControl.value).toBeNull();
  });

  it('preserves each keystroke after a programmatic date change', async () => {
    const { fixture, form, first, firstDate } = await open();
    form.controls.first.setValue('2026-11-01');
    await fixture.whenStable();
    first.value = '';
    let typed = '';
    for (const character of '1985/1/12') {
      typed += character;
      first.value += character;
      first.dispatchEvent(new Event('input', { bubbles: true }));
      await fixture.whenStable();
      expect(first.value).toBe(typed);
      expect(firstDate.pickerControl.value).toEqual(new Date(2026, 10, 1));
    }
    expect(form.value.first).toBe('1985-01-12');
    first.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    await fixture.whenStable();
    expect(first.value).toBe('1985-01-12');
    expect(firstDate.pickerControl.value).toEqual(new Date(1985, 0, 12));
  });
});
