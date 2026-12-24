import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Component, signal, viewChild } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzInputModule } from 'ng-zorro-antd/input';
import { Subject } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { z } from 'zod';

import { contractChecks, generatedSchemas } from '../../core/contract-checks';
import { FormSubmission, setEditable } from '../../core/form-submission';
import { RowList } from '../../core/row-list';
import { RepeatableRows } from './repeatable-rows';

const schema = z.object({ phones: z.array(z.string().min(1).max(6)) });

@Component({
  imports: [ReactiveFormsModule, NzInputModule, RepeatableRows],
  providers: [{ provide: generatedSchemas, useValue: new Set([schema]) }],
  template: `
    <form [formGroup]="form" (ngSubmit)="save()">
      <app-repeatable-rows
        [rows]="phones"
        label="電話"
        addText="新增電話"
        [max]="3"
        (rowBlur)="checks.blur('phones', $event)"
      >
        <ng-template let-row let-i="index">
          <input nz-input [formControl]="row" [attr.aria-label]="'電話 ' + (i + 1)" />
        </ng-template>
      </app-repeatable-rows>
      <button type="submit">儲存</button>
    </form>
  `,
})
class Host {
  readonly phones = new RowList(() => new FormControl('', { nonNullable: true }), true);
  readonly form = new FormGroup({ phones: this.phones });
  readonly list = viewChild.required(RepeatableRows);
  readonly checks = contractChecks(schema, this.form.controls, { phones: '電話' }, (_, i) =>
    this.list().focus(i!),
  );
  readonly editable = signal(true);
  readonly unknown = signal(false);
  readonly response = new Subject<void>();
  readonly request = vi.fn<(body: string[]) => Subject<void>>(() => this.response);
  readonly submission = new FormSubmission({
    form: this.form,
    record: signal(1),
    canSave: this.editable,
    applyEditable: (editable) => setEditable(this.form, editable),
    idempotent: { outcomeUnknown: this.unknown, resend: vi.fn(), forget: vi.fn() },
  });

  save(): void {
    this.checks.save(() =>
      this.submission.send(() => this.request(this.phones.requestValues()), vi.fn()),
    );
  }

  reject(field: string, message: string): void {
    this.response.error(
      new HttpErrorResponse({
        status: 422,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
        error: {
          type: 'about:blank',
          status: 422,
          title: '資料有誤',
          code: 'test.invalid_input',
          errors: [{ field, message, code: 'test.field' }],
        },
      }),
    );
  }
}

function setup(values: string[] = []) {
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  const root: HTMLElement = fixture.nativeElement;
  const render = () => fixture.detectChanges();
  const inputs = () => Array.from(root.querySelectorAll('input'));
  const buttons = () => Array.from(root.querySelectorAll<HTMLButtonElement>('button[type=button]'));
  const add = () => buttons().at(-1)!;
  const row = (i: number) => root.querySelectorAll('nz-form-control')[i];
  function click(button: HTMLButtonElement) {
    button.focus();
    button.click();
    render();
  }
  function fill(index: number, value: string) {
    const field = inputs()[index];
    field.focus();
    field.value = value;
    field.dispatchEvent(new Event('input'));
    render();
  }
  render();
  for (const value of values) {
    click(add());
    fill(inputs().length - 1, value);
  }
  return {
    host,
    root,
    render,
    inputs,
    buttons,
    add,
    row,
    click,
    fill,
    save: () => click(root.querySelector('button[type=submit]')!),
  };
}

describe('RepeatableRows', () => {
  it('starts empty, counts blank rows towards the limit and focuses each added field', () => {
    const page = setup();
    expect(page.inputs()).toHaveLength(0);
    expect(page.root.querySelector('nz-form-label')?.textContent).toContain('電話');
    expect(page.add().textContent).toContain('新增電話');
    for (let i = 0; i < 3; i++) {
      page.click(page.add());
      expect(document.activeElement).toBe(page.inputs()[i]);
      expect(page.buttons()[i].getAttribute('aria-label')).toBe(`移除第 ${i + 1} 筆`);
      expect(page.buttons()[i].classList).toContain('ant-btn-sm');
    }
    expect(page.root.textContent).toContain('最多 3 筆');
    expect(page.add().disabled).toBe(true);
    page.add().click();
    expect(page.host.phones.length).toBe(3);
    expect(page.host.request).not.toHaveBeenCalled();
  });

  it('uses native buttons with tabIndex zero and focuses the successor or add, down to zero', () => {
    const page = setup(['1', '2']);
    const actions = page.root.querySelectorAll<HTMLElement>('.actions > *');
    const add = Array.from(actions).filter((element) => element.textContent.trim() === '新增電話');
    const remove = page.root.querySelectorAll<HTMLElement>('[aria-label^="移除第"]');
    expect(add).toHaveLength(1);
    expect(remove).toHaveLength(2);
    for (const button of [...add, ...remove]) {
      expect(button).toBeInstanceOf(HTMLButtonElement);
      expect(button.tabIndex).toBe(0);
    }
    page.click(page.add());
    const third = page.inputs()[2];
    page.click(page.buttons()[1]);
    expect(document.activeElement).toBe(third);
    expect(page.add().tabIndex).toBe(0);
    expect(page.add().disabled).toBe(false);
    expect(page.buttons()[1].getAttribute('aria-label')).toBe('移除第 2 筆');
    page.click(page.buttons()[1]);
    expect(document.activeElement).toBe(page.add());
    page.click(page.buttons()[0]);
    expect(document.activeElement).toBe(page.add());
    expect(page.inputs()).toHaveLength(0);
    expect(page.host.request).not.toHaveBeenCalled();
    page.save();
    expect(page.host.request).toHaveBeenCalledWith([]);
  });

  it('shows the backend list error after the rows and before the actions', () => {
    const page = setup(['1', '1']);
    page.save();
    page.host.reject('phones', '電話不可重複');
    page.render();
    const error = page.root.querySelector('[role="alert"]')!;
    expect(error.textContent).toContain('電話不可重複');
    expect(error.previousElementSibling).toBe(page.row(1).closest('nz-form-item'));
    expect(error.nextElementSibling?.contains(page.add())).toBe(true);
    expect(page.host.submission.formErrors()).toEqual(['資料有誤']);
    page.fill(1, '2');
    expect(page.root.textContent).not.toContain('電話不可重複');
  });

  it('omits all blanks without required errors', () => {
    const page = setup(['', '   ', '\t']);
    page.save();
    expect(page.host.request).toHaveBeenCalledWith([]);
    expect(page.root.textContent).not.toContain('請填寫');
  });

  it.each([
    ['1', '2'],
    ['1', '  ', '2'],
  ])('keeps submitted row identity across failure and removal (%s, %s)', (...values: string[]) => {
    const page = setup(values);
    const last = values.length - 1;
    page.save();
    expect(page.host.request).toHaveBeenCalledWith(['1', '2']);
    page.host.reject('phones[1]', '電話格式不正確');
    page.render();
    expect(page.host.submission.formErrors()).toEqual(['資料有誤']);
    expect(page.inputs().map((input) => input.value)).toEqual(values);
    for (let i = 0; i < last; i++) {
      expect(page.row(i).textContent).not.toContain('電話格式不正確');
    }
    expect(page.row(last).textContent).toContain('電話格式不正確');
    page.click(page.buttons()[0]);
    expect(page.row(last - 1).textContent).toContain('電話格式不正確');
    page.fill(last - 1, '3');
    expect(page.row(last - 1).textContent).not.toContain('電話格式不正確');
  });

  it('checks only the blurred row, then all rows on save and focuses the first invalid field', () => {
    const page = setup(['1', '', '']);
    page.fill(2, '1234567');
    expect(page.row(2).textContent).not.toContain('電話最多 6 字');
    page.fill(1, '12345678');
    expect(page.row(2).textContent).toContain('電話最多 6 字');
    expect(page.row(1).textContent).not.toContain('電話最多 6 字');
    page.host.save();
    page.render();
    expect(page.host.request).not.toHaveBeenCalled();
    expect(page.row(0).textContent).not.toContain('電話最多 6 字');
    expect(page.row(1).textContent).toContain('電話最多 6 字');
    expect(document.activeElement).toBe(page.inputs()[1]);
    const first = page.row(1).closest('nz-form-item');
    const second = page.row(2).closest('nz-form-item');
    expect(first).not.toBe(second);
    expect(first?.classList).toContain('ant-form-item-with-help');
    page.fill(1, '  ');
    expect(first?.classList).not.toContain('ant-form-item-with-help');
    expect(second?.classList).toContain('ant-form-item-with-help');
    expect(page.host.phones.at(1).errors).toBeNull();
    page.save();
    expect(document.activeElement).toBe(page.inputs()[2]);
  });

  describe.each([{ values: [] }, { values: ['1', '2'] }])('with rows $values', ({ values }) => {
    it.each(['read-only', 'saving', 'unknown'])(
      'locks every field and action while %s',
      (state) => {
        const page = setup(values);
        if (state === 'read-only') {
          page.host.editable.set(false);
        } else {
          page.save();
          if (state === 'unknown') {
            page.host.unknown.set(true);
            page.host.response.error(new HttpErrorResponse({ status: 0 }));
            expect(page.host.submission.saving()).toBe(false);
            expect(page.host.submission.outcomeUnknown()).toBe(true);
          }
        }
        page.render();
        expect(page.add().disabled).toBe(true);
        for (const control of [...page.inputs(), ...page.buttons()]) {
          expect(control.disabled).toBe(true);
          control.click();
        }
        expect(page.host.phones.getRawValue()).toEqual(values);
      },
    );
  });
});
