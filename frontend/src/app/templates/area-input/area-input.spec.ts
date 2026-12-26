import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { AreaInput } from './area-input';

@Component({
  imports: [AreaInput, ReactiveFormsModule],
  template: '<app-area-input [formControl]="area" />',
})
class Host {
  readonly area = new FormControl<number | null>(825);
}

describe('AreaInput', () => {
  function setup() {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const area = fixture.componentInstance.area;
    const input: HTMLInputElement = fixture.nativeElement.querySelector('input');
    function enter(text: string) {
      input.value = text;
      input.dispatchEvent(new Event('input'));
    }
    return { area, input, enter };
  }

  it.each([
    ['8.25', 825],
    ['5.1', 510],
    ['0.29', 29],
    [' １，２３４．５６　', 123456],
    ['1,000', 100000],
    ['.01', 1],
    ['　 ', null],
    ['', null],
  ] as const)('converts %s exactly to hundredths', (text, expected) => {
    const { area, enter } = setup();
    enter(text);
    expect(area.value).toBe(expected);
    expect(area.valid).toBe(true);
  });

  it.each(['0', '-1', '1.000', '0.001', '1,23', 'a', '1e3'])(
    'rejects %s until corrected',
    (text) => {
      const { area, enter } = setup();
      enter(text);
      expect(area.getError('area')).toBe('坪數須為大於 0 的數字，最多兩位小數');
      enter('0.01');
      expect(area.valid).toBe(true);
      expect(area.value).toBe(1);
    },
  );

  it('renders external updates and marks the control touched on blur', () => {
    const { area, input } = setup();
    expect(input.value).toBe('8.25');
    area.setValue(29);
    TestBed.tick();
    expect(input.value).toBe('0.29');
    input.dispatchEvent(new Event('blur'));
    expect(area.touched).toBe(true);
    area.reset();
    TestBed.tick();
    expect(input.value).toBe('');
  });
});
