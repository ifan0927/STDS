import { Component, input } from '@angular/core';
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
  readonly limitSecond = input(false);
  readonly afterToday = afterToday;
  readonly form = new FormGroup({
    first: new FormControl('2000-02-29', { nonNullable: true }),
    second: new FormControl('', { nonNullable: true }),
  });
}

describe('DateInput', () => {
  async function open(limitSecond = false) {
    TestBed.configureTestingModule({
      providers: [provideNzDateFnsAdapter({ locale: zhTW })],
    });
    const fixture = TestBed.createComponent(TestForm);
    fixture.componentRef.setInput('limitSecond', limitSecond);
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
    return { secondPicker, form: fixture.componentInstance.form, first, second, type };
  }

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
});
