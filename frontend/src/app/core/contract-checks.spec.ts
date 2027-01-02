import { Component, ElementRef, inject, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Subject } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { z } from 'zod';

import { GetUserParams } from '../api/generated/zod/platform/platform.zod';
import { NewRoom, UserDetails } from '../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks, generatedSchemas } from './contract-checks';
import { FormSubmission, setEditable } from './form-submission';

const schema = z.object({
  locked: z.string().min(1),
  title: z.string().min(1),
  note: z.string().max(4),
  name: z.string().min(2),
  code: z.string().regex(/^([A-Z]+)?$/),
  category: z.enum(['room', 'public']),
  count: z.number().min(0).max(5),
  date: z.iso.date(),
  end: z.iso.date().nullable(),
});

const labels = {
  locked: '帳號',
  title: '標題',
  note: '備註',
  name: '名稱',
  code: '代碼',
  category: '類別',
  count: '數量',
  date: '日期',
  end: '結束日',
};

type Field = keyof typeof labels;

@Component({
  imports: [ReactiveFormsModule],
  providers: [{ provide: generatedSchemas, useValue: new Set([schema]) }],
  template: `
    <form [formGroup]="form" (ngSubmit)="save()">
      @for (key of keys; track key) {
        <label [for]="key">{{ labels[key] }}</label>
        @if (key === 'category') {
          <select [id]="key" [formControlName]="key" (focusout)="checks.blur(key)">
            <option value=""></option>
            <option value="room">房間</option>
          </select>
        } @else if (key === 'count') {
          <input [id]="key" type="number" [formControlName]="key" (focusout)="checks.blur(key)" />
        } @else {
          <input [id]="key" [formControlName]="key" (focusout)="checks.blur(key)" />
        }
        <span [id]="key + '-error'">{{ form.controls[key].getError('contract') }}</span>
      }
      <button type="submit" [disabled]="submission.saving()">儲存</button>
    </form>
  `,
})
class TestForm {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly keys = Object.keys(labels) as Field[];
  readonly labels = labels;
  readonly form = new FormGroup({
    locked: new FormControl({ value: '', disabled: true }),
    title: new FormControl(''),
    note: new FormControl(''),
    name: new FormControl('小明'),
    code: new FormControl(''),
    category: new FormControl(''),
    count: new FormControl<number | null>(null),
    date: new FormControl(''),
    end: new FormControl<string | null>(null),
  });
  readonly checks = contractChecks(schema, this.form.controls, labels, (key) =>
    this.host.nativeElement.querySelector<HTMLElement>('#' + key)?.focus(),
  );
  readonly response = new Subject<void>();
  readonly request = vi.fn(() => this.response);
  readonly submission = new FormSubmission({
    record: signal('record'),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => {
      for (const key of this.keys) {
        setEditable(this.form.controls[key], editable && key !== 'locked');
      }
    },
  });

  save(): void {
    this.checks.save(() => this.submission.send(this.request, vi.fn()));
  }
}

function setup() {
  const fixture = TestBed.createComponent(TestForm);
  fixture.detectChanges();
  const host: HTMLElement = fixture.nativeElement;
  const field = (key: Field) =>
    host.querySelector<HTMLInputElement | HTMLSelectElement>('#' + key)!;
  const button = host.querySelector('button')!;
  return {
    ...fixture.componentInstance,
    field,
    button,
    error(key: Field) {
      fixture.detectChanges();
      return host.querySelector('#' + key + '-error')?.textContent;
    },
    enter(key: Field, value: string) {
      const input = field(key);
      input.focus();
      input.value = value;
      input.dispatchEvent(new Event(key === 'category' ? 'change' : 'input'));
    },
    save() {
      button.click();
      fixture.detectChanges();
    },
  };
}

const valid = { title: ' ', category: 'room', count: 0, date: '2024-02-29' };

describe('contractChecks', () => {
  it('checks readiness without showing errors or touching fields', () => {
    const { checks, form } = setup();
    expect(checks.canSubmit()).toBe(false);
    expect(form.valid).toBe(true);
    expect(form.touched).toBe(false);
    form.patchValue(valid);
    expect(checks.canSubmit()).toBe(true);
  });

  it('rejects a page-defined schema even when it copies a generated shape', () => {
    const controls = { email: new FormControl(''), displayName: new FormControl('') };
    const copy = UserDetails.extend({ email: z.string() });
    expect(() =>
      TestBed.runInInjectionContext(() =>
        contractChecks(copy, controls, { email: '信箱', displayName: '顯示名稱' }, vi.fn()),
      ),
    ).toThrow('Expected a generated contract schema');
  });

  it.each([
    ['number', '房號', 20],
    ['floor', '樓層', 10],
  ] as const)(
    'distinguishes malformed Unicode from the trimmed NewRoom %s limit',
    (field, label, limit) => {
      const controls = {
        propertyId: new FormControl(''),
        number: new FormControl(''),
        type: new FormControl(''),
        hasMeter: new FormControl(true),
        floor: new FormControl(''),
        areaHundredths: new FormControl(null),
        rents: new FormControl([]),
        facilityIds: new FormControl([]),
        note: new FormControl(''),
      };
      const checks = TestBed.runInInjectionContext(() =>
        contractChecks(
          NewRoom,
          controls,
          {
            propertyId: '物業',
            number: '房號',
            type: '房型',
            hasMeter: '電表',
            floor: '樓層',
            areaHundredths: '坪數',
            rents: '租金',
            facilityIds: '設備',
            note: '備註',
          },
          vi.fn(),
        ),
      );
      const control = controls[field];
      control.setValue('A\ud800');
      checks.blur(field);
      expect(control.getError('contract')).toBe(label + '格式不正確');
      control.setValue('　' + '𠮷'.repeat(limit) + ' ');
      checks.blur(field);
      expect(control.errors).toBeNull();
    },
  );

  it('reads required and maximum lengths from the generated UserDetails', () => {
    const email = new FormControl('');
    const displayName = new FormControl('名'.repeat(101));
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(
        UserDetails,
        { email, displayName },
        { email: '信箱', displayName: '顯示名稱' },
        vi.fn(),
      ),
    );
    const send = vi.fn();
    checks.save(send);
    expect(email.getError('contract')).toBe('請填寫信箱');
    expect(displayName.getError('contract')).toBe('顯示名稱最多 100 字');
    expect(send).not.toHaveBeenCalled();

    email.setValue('x'.repeat(255));
    displayName.setValue('');
    checks.save(send);
    expect(email.getError('contract')).toBe('信箱最多 254 字');
    expect(displayName.getError('contract')).toBe('請填寫顯示名稱');
    email.setValue('x');
    displayName.setValue('名'.repeat(100));
    checks.save(send);
    expect(send).toHaveBeenCalledOnce();
  });

  it('waits for save on empty fields, skips locks and focuses the first error', () => {
    const page = setup();
    for (const key of page.keys) {
      page.field(key).focus();
      page.field(key).blur();
      expect(page.error(key)).toBe('');
    }
    expect(page.button.disabled).toBe(false);
    page.save();
    expect(page.request).not.toHaveBeenCalled();
    expect(page.button.disabled).toBe(false);
    expect(document.activeElement).toBe(page.field('title'));
    expect(page.error('locked')).toBe('');
    expect(page.error('title')).toBe('請填寫標題');
    expect(page.error('note')).toBe('');
    expect(page.error('category')).toBe('請選擇類別');
    expect(page.error('count')).toBe('請填寫數量');
    expect(page.error('date')).toBe('請填寫日期');
    expect(page.error('end')).toBe('');

    page.enter('title', ' ');
    expect(page.error('title')).toBe('');
    page.save();
    expect(document.activeElement).toBe(page.field('category'));
    page.enter('category', 'room');
    expect(page.error('category')).toBe('');
  });

  it.each<[Field, string, string, string]>([
    ['note', '12345', '備註最多 4 字', '1234'],
    ['name', '名', '名稱至少 2 字', '名字'],
    ['code', 'a', '代碼格式不正確', 'A'],
    ['count', '-1', '數量不可小於 0', '0'],
    ['count', '6', '數量不可大於 5', '5'],
    ['date', '2025-02-29', '日期格式不正確', '2024-02-29'],
  ])('shows %s error for %s on blur and clears on edit', (key, bad, message, good) => {
    const page = setup();
    page.enter(key, bad);
    expect(page.error(key)).toBe('');
    page.field(key).blur();
    expect(page.error(key)).toBe(message);
    page.enter(key, good);
    expect(page.error(key)).toBe('');
    page.enter(key, bad);
    expect(page.error(key)).toBe('');
    page.field(key).blur();
    expect(page.error(key)).toBe(message);
  });

  it('blocks an untouched prefill and disables save only during the request', () => {
    const page = setup();
    page.form.patchValue({ ...valid, note: '12345' });
    expect(page.form.untouched).toBe(true);
    expect(page.error('note')).toBe('');
    page.save();
    expect(page.error('note')).toBe('備註最多 4 字');
    expect(document.activeElement).toBe(page.field('note'));
    expect(page.request).not.toHaveBeenCalled();
    expect(page.button.disabled).toBe(false);
    page.enter('note', '');
    page.save();
    expect(page.request).toHaveBeenCalledOnce();
    expect(page.button.disabled).toBe(true);
    page.response.error(new Error());
    expect(page.error('note')).toBe('');
    expect(page.button.disabled).toBe(false);
  });

  it('allows a nullable date cleared to an empty string', () => {
    const page = setup();
    page.form.patchValue({ ...valid, end: '2025-01-01' });
    page.enter('end', '');
    page.save();
    expect(page.error('end')).toBe('');
    expect(page.request).toHaveBeenCalledOnce();
  });

  it('reports the minimum length for empty text only on save', () => {
    const page = setup();
    page.form.patchValue(valid);
    page.enter('name', '');
    page.field('name').blur();
    expect(page.error('name')).toBe('');
    page.save();
    expect(page.error('name')).toBe('名稱至少 2 字');
    expect(document.activeElement).toBe(page.field('name'));
    expect(page.request).not.toHaveBeenCalled();
  });

  it('rechecks missing values after a blocked save until frontend checks pass', () => {
    const page = setup();
    page.form.patchValue({ ...valid, title: '' });
    page.save();
    expect(page.error('title')).toBe('請填寫標題');
    page.enter('title', '甲');
    expect(page.error('title')).toBe('');
    page.enter('title', '');
    expect(page.error('title')).toBe('請填寫標題');

    page.enter('title', '乙');
    page.save();
    expect(page.request).toHaveBeenCalledOnce();
    page.response.error(new Error());
    page.enter('title', '');
    expect(page.error('title')).toBe('');
  });

  it('allows an empty generated UUID without a minimum length', () => {
    const id = new FormControl('');
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(GetUserParams, { id }, { id: '識別碼' }, vi.fn()),
    );
    const send = vi.fn();
    checks.save(send);
    expect(id.hasError('contract')).toBe(false);
    expect(send).toHaveBeenCalledOnce();
  });

  it('checks a previously locked field on the next save', () => {
    const page = setup();
    page.save();
    expect(page.error('locked')).toBe('');
    page.form.patchValue(valid);
    page.form.controls.locked.enable();
    page.save();
    expect(page.error('locked')).toBe('請填寫帳號');
    expect(document.activeElement).toBe(page.field('locked'));
    expect(page.request).not.toHaveBeenCalled();
  });

  it('preserves backend errors alongside a contract error on the same field', () => {
    const page = setup();
    page.form.patchValue({ ...valid, note: '12345' });
    page.form.controls.note.setErrors({ server: ['拒絕'] });
    page.save();
    expect(page.error('note')).toBe('備註最多 4 字');
    expect(page.request).not.toHaveBeenCalled();
    expect(page.form.controls.note.getError('server')).toEqual(['拒絕']);
  });
});

describe('record selection', () => {
  it('focuses a missing required UUID only on save and clears the hint on selection', () => {
    const id = new FormControl<string | null>(null);
    const focus = vi.fn();
    const send = vi.fn();
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(GetUserParams, { id }, { id: '房東' }, focus),
    );

    checks.blur('id');
    expect(id.errors).toBeNull();
    checks.save(send);
    expect(send).not.toHaveBeenCalled();
    expect(focus).toHaveBeenCalledWith('id', undefined);
    expect(id.getError('contract')).toBe('請選擇房東');

    id.setValue('5f40c93a-71a1-45c7-9f8e-43241df17a1f');
    expect(id.errors).toBeNull();
    checks.save(send);
    expect(send).toHaveBeenCalledOnce();
  });

  function patternedField(field: z.ZodString | z.ZodUUID) {
    const fields = z.object({ value: field });
    TestBed.configureTestingModule({
      providers: [{ provide: generatedSchemas, useValue: new Set([fields]) }],
    });
    const value = new FormControl<string | null>(null);
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(fields, { value }, { value: '房東' }, vi.fn()),
    );
    const send = vi.fn();
    checks.save(send);
    return { value, send };
  }

  it('requires a cleared UUID even when the pattern reports regex format', () => {
    const uuid = z.uuid().regex(/^[0-9a-f-]+$/);
    expect(uuid.format).toBe('regex');
    const { value, send } = patternedField(uuid);
    expect(value.getError('contract')).toBe('請選擇房東');
    expect(send).not.toHaveBeenCalled();
  });

  it('does not treat plain regex text without a minimum length as a selection', () => {
    const { value, send } = patternedField(z.string().regex(/^[0-9a-f-]+$/));
    expect(value.errors).toBeNull();
    expect(send).toHaveBeenCalledOnce();
  });

  it('accepts cleared nullable and optional UUIDs', () => {
    const fields = z.object({ landlord: z.uuid().nullable(), contact: z.uuid().optional() });
    TestBed.configureTestingModule({
      providers: [{ provide: generatedSchemas, useValue: new Set([fields]) }],
    });
    const landlord = new FormControl(null);
    const contact = new FormControl(null);
    const send = vi.fn();
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(
        fields,
        { landlord, contact },
        { landlord: '房東', contact: '聯絡人' },
        vi.fn(),
      ),
    );
    checks.save(send);
    expect(send).toHaveBeenCalledOnce();
    expect(landlord.errors).toBeNull();
    expect(contact.errors).toBeNull();
  });
});
