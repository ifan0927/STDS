import { Component, viewChild } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { describe, expect, it, vi } from 'vitest';

import type { RoomRent } from '../../api/generated/client/model';
import { rentPayload, type RentValue } from '../../core/room-rent';
import { RentInput } from './rent-input';

@Component({
  imports: [ReactiveFormsModule, RentInput],
  template: '<app-rent-input [formControl]="control" />',
})
class Host {
  readonly control = new FormControl<RentValue[]>([], { nonNullable: true });
  readonly rents = viewChild.required(RentInput);
  readonly send = vi.fn();

  save() {
    if (this.rents().checkForSave()) this.send(this.control.value);
  }
}

function setup(initial: RoomRent[] = []) {
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  host.control.setValue(initial);
  fixture.detectChanges();
  const root: HTMLElement = fixture.nativeElement;
  const inputs = [...root.querySelectorAll('input')];
  const amounts = [...root.querySelectorAll('[nz-typography]')];
  const text = (element: Element) => element.textContent?.trim();
  function edit(index: number, value: string) {
    inputs[index].value = value;
    inputs[index].dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }
  function blur(index: number) {
    inputs[index].dispatchEvent(new Event('blur'));
    fixture.detectChanges();
  }
  function save() {
    host.save();
    fixture.detectChanges();
  }
  function error(index: number) {
    return text(inputs[index].closest('nz-form-control')!);
  }
  return { fixture, host, root, inputs, amounts, text, edit, blur, save, error };
}

describe('RentInput', () => {
  it('renders four named rows with one header and default months', () => {
    const { root, inputs, amounts, text } = setup();
    expect([...root.querySelectorAll('nz-form-label')].map(text)).toEqual([
      '繳法',
      '月租金（元）',
      '計費月數',
      '每期應繳',
    ]);
    const rows = root.querySelectorAll('div[nz-row]');
    expect(rows).toHaveLength(4);
    for (const row of rows) {
      expect([...row.children].map((col) => col.className.match(/ant-col-(\d+)/)?.[1])).toEqual([
        '4',
        '8',
        '6',
        '6',
      ]);
    }
    expect(inputs.map((input) => input.getAttribute('aria-label'))).toEqual(
      ['年繳', '半年繳', '季繳', '月繳'].flatMap((name) => [name + '月租金', name + '計費月數']),
    );
    expect(inputs.map((input) => input.value)).toEqual(['', '12', '', '6', '', '3', '', '1']);
    expect(amounts.map(text)).toEqual(['—', '—', '—', '—']);
  });

  it('seeds a pristine control with an ordered payload for an unedited save', () => {
    const rents: RoomRent[] = [
      { cycle: 'monthly', monthlyRent: 8800, billingHalfMonths: 2, amountDue: 8800 },
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23, amountDue: 92000 },
    ];
    const expected = [
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 },
      { cycle: 'monthly', monthlyRent: 8800, billingHalfMonths: 2 },
    ];
    const { host, save } = setup();
    const payload = rentPayload(rents);
    expect(payload).toEqual(expected);
    expect(rents[0].cycle).toBe('monthly');
    host.control.setValue(payload);
    save();
    expect(host.control.pristine).toBe(true);
    expect(host.send).toHaveBeenCalledWith(expected);
  });

  it('accepts a full-width decimal point in billing months', () => {
    const { host, edit } = setup();
    edit(0, '8000');
    edit(1, '１１．５');
    expect(host.control.value).toEqual([
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 },
    ]);
  });

  it('loads existing rents by cycle and resets errors with the record', () => {
    const { host, inputs, amounts, text, edit, save, fixture, error } = setup([
      { cycle: 'monthly', monthlyRent: 8800, billingHalfMonths: 2, amountDue: 8800 },
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23, amountDue: 92000 },
    ]);
    expect(inputs.map((input) => input.value)).toEqual([
      '8000',
      '11.5',
      '',
      '6',
      '',
      '3',
      '8800',
      '1',
    ]);
    expect(amounts.map(text)).toEqual(['$92,000', '—', '—', '$8,800']);
    edit(1, '');
    save();
    expect(error(1)).toBe('請填寫計費月數');
    host.control.reset();
    fixture.detectChanges();
    expect(inputs.map((input) => input.value)).toEqual(['', '12', '', '6', '', '3', '', '1']);
    expect(error(0)).toBe('');
    expect(error(1)).toBe('');
  });

  it('emits only offered cycles in order and preserves typed text on blur', () => {
    const { host, inputs, edit, blur, save, text, amounts, error } = setup();
    edit(6, '8800');
    edit(4, '8400');
    edit(2, '８２００');
    edit(0, ' 8,000 ');
    expect(text(amounts[0])).toBe('$96,000');
    edit(1, ' １１.５ ');
    expect(text(amounts[0])).toBe('$92,000');
    [0, 1, 2].forEach(blur);
    expect(inputs.slice(0, 3).map((input) => input.value)).toEqual([
      ' 8,000 ',
      ' １１.５ ',
      '８２００',
    ]);
    expect(host.control.touched).toBe(true);
    expect(host.control.value).toEqual([
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 },
      { cycle: 'semiannual', monthlyRent: 8200, billingHalfMonths: 12 },
      { cycle: 'quarterly', monthlyRent: 8400, billingHalfMonths: 6 },
      { cycle: 'monthly', monthlyRent: 8800, billingHalfMonths: 2 },
    ]);
    edit(2, ' ');
    edit(3, 'bad');
    blur(3);
    expect(error(3)).toBe('');
    save();
    expect(error(3)).toBe('');
    expect(host.control.valid).toBe(true);
    expect(host.send).toHaveBeenCalledWith([
      { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 },
      { cycle: 'quarterly', monthlyRent: 8400, billingHalfMonths: 6 },
      { cycle: 'monthly', monthlyRent: 8800, billingHalfMonths: 2 },
    ]);
    expect(text(amounts[1])).toBe('—');
  });

  it('requires a cycle only on save and focuses annual rent', () => {
    const { host, inputs, blur, save, error, edit } = setup();
    blur(0);
    expect(error(0)).toBe('');
    save();
    expect(host.send).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(inputs[0]);
    expect(error(0)).toBe('至少填一種繳法');
    edit(6, '8000');
    expect(error(0)).toBe('');
    expect(host.control.valid).toBe(true);
  });

  it('waits for save on missing months and focuses the first error in row order', () => {
    const { host, inputs, edit, blur, save, error } = setup();
    edit(4, '-1');
    edit(3, '');
    edit(2, '8200');
    blur(3);
    expect(error(3)).toBe('');
    save();
    expect(document.activeElement).toBe(inputs[3]);
    expect(error(3)).toBe('請填寫計費月數');
    expect(error(4)).toBe('月租金須為大於 0 的整數');
    edit(2, '');
    expect(error(3)).toBe('');
    save();
    expect(document.activeElement).toBe(inputs[4]);
    expect(host.send).not.toHaveBeenCalled();
  });

  it.each([
    ['0', '$0'],
    ['-1', '-$3'],
    ['1.2', '$3.6'],
    ['abc', '—'],
    ['1e4', '—'],
    ['0x10', '—'],
  ])('rejects rent %s on blur', (value, amount) => {
    const { host, amounts, text, edit, blur, error, save } = setup();
    edit(4, value);
    expect(text(amounts[2])).toBe(amount);
    expect(amounts[2].classList.contains('ant-typography-danger')).toBe(value === '1.2');
    expect(error(4)).toBe('');
    blur(4);
    expect(error(4)).toBe('月租金須為大於 0 的整數');
    save();
    expect(host.control.invalid).toBe(true);
    expect(host.send).not.toHaveBeenCalled();
    edit(4, '8000');
    expect(error(4)).toBe('');
  });

  it.each([
    [0, '12.5', '最多 12 個月', '$100,000'],
    [1, '6.5', '最多 6 個月', '$52,000'],
    [2, '3.5', '最多 3 個月', '$28,000'],
    [3, '1.5', '最多 1 個月', '$12,000'],
    [2, '0', '以 0.5 個月為單位', '$0'],
    [2, '-1', '以 0.5 個月為單位', '-$8,000'],
    [2, '1.25', '以 0.5 個月為單位', '$10,000'],
    [2, 'abc', '以 0.5 個月為單位', '—'],
  ] as const)('checks row %i with %s months on blur', (row, value, message, amount) => {
    const { host, inputs, amounts, text, edit, blur, error, save } = setup();
    const index = row * 2 + 1;
    edit(index - 1, '8000');
    edit(index, value);
    expect(text(amounts[row])).toBe(amount);
    expect(error(index)).toBe('');
    blur(index);
    expect(error(index)).toBe(message);
    save();
    expect(document.activeElement).toBe(inputs[index]);
    expect(host.send).not.toHaveBeenCalled();
    edit(index, '0.5');
    expect(error(index)).toBe('');
    expect(host.control.valid).toBe(true);
  });

  it('reports fractional dollars on months when rent loses focus first', () => {
    const { edit, blur, error } = setup();
    edit(1, '11.5');
    edit(0, '8001');
    expect(error(1)).toBe('');
    blur(0);
    expect(error(1)).toBe('每期應繳須為整數元');
  });

  it('shows fractional dollars exactly in danger colour and blocks save', () => {
    const { host, inputs, edit, blur, error, amounts, text, save } = setup();
    edit(0, '8001');
    blur(0);
    edit(1, '11.5');
    expect(text(amounts[0])).toBe('$92,011.5');
    expect(amounts[0].classList.contains('ant-typography-danger')).toBe(true);
    expect(error(1)).toBe('');
    blur(1);
    expect(error(1)).toBe('每期應繳須為整數元');
    save();
    expect(document.activeElement).toBe(inputs[1]);
    expect(host.send).not.toHaveBeenCalled();
    edit(0, '8000');
    expect(error(1)).toBe('');
    expect(amounts[0].classList.contains('ant-typography-danger')).toBe(false);
    expect(text(amounts[0])).toBe('$92,000');
  });

  it('does not round invalid input or lose a half dollar on multiplication', () => {
    const { edit, blur, error, amounts, text, host } = setup();
    edit(0, '8000.00000000000001');
    blur(0);
    expect(error(0)).toBe('月租金須為大於 0 的整數');
    edit(0, '9007199254740991');
    edit(1, '1.5');
    expect(text(amounts[0])).toBe('$13,510,798,882,111,486.5');
    expect(host.control.invalid).toBe(true);
  });

  it('passes the save check when an incomplete control is disabled', () => {
    const { host } = setup();
    expect(host.control.invalid).toBe(true);
    host.control.disable();
    expect(host.rents().checkForSave()).toBe(true);
  });

  it('locks all fields while saving or read-only without hiding content', () => {
    const { host, inputs, edit, fixture, amounts, text } = setup();
    edit(6, '8800');
    host.control.disable();
    fixture.detectChanges();
    expect(inputs.every((input) => input.disabled)).toBe(true);
    expect(inputs[6].value).toBe('8800');
    expect(text(amounts[3])).toBe('$8,800');
    host.control.enable();
    fixture.detectChanges();
    expect(inputs.every((input) => !input.disabled)).toBe(true);
  });
});
