import { TestBed } from '@angular/core/testing';
import { FormControl } from '@angular/forms';
import { describe, expect, it, vi } from 'vitest';
import { z } from 'zod';

import { contractChecks, generatedSchemas } from './contract-checks';
import { RowList } from './row-list';

const schema = z.object({
  title: z.string().min(1),
  codes: z.array(
    z
      .string()
      .min(1)
      .regex(/^[A-Z]+$/),
  ),
  count: z.number().min(1),
});

function setup() {
  TestBed.configureTestingModule({
    providers: [{ provide: generatedSchemas, useValue: new Set([schema]) }],
  });
  const codes = new RowList(() => new FormControl('', { nonNullable: true }));
  const title = new FormControl('A');
  const count = new FormControl(1);
  const focus = vi.fn();
  const send = vi.fn();
  const checks = TestBed.runInInjectionContext(() =>
    contractChecks(
      schema,
      { title, codes, count },
      { title: '名稱', codes: '代碼', count: '筆數' },
      focus,
    ),
  );
  codes.push([codes.createRow(), codes.createRow()]);
  return { codes, title, count, focus, send, checks };
}

describe('contractChecks list fields', () => {
  const list = z.array(z.string().max(2));
  it.each([
    ['optional', list.optional()],
    ['nullable', list.nullable()],
    ['combined', list.nullable().optional().default([])],
  ] as const)('validates individual rows of a %s list', (_, field) => {
    const request = z.object({ codes: field });
    TestBed.configureTestingModule({
      providers: [{ provide: generatedSchemas, useValue: new Set([request]) }],
    });
    const codes = new RowList(() => new FormControl('AB', { nonNullable: true }));
    codes.push([codes.createRow(), codes.createRow()]);
    const checks = TestBed.runInInjectionContext(() =>
      contractChecks(request, { codes }, { codes: '代碼' }, vi.fn()),
    );
    const send = vi.fn();
    codes.at(1).setValue('ABC');
    checks.blur('codes', 1);
    expect(codes.at(1).getError('contract')).toBe('代碼最多 2 字');
    checks.save(send);
    expect(codes.at(0).errors).toBeNull();
    expect(send).not.toHaveBeenCalled();
    codes.at(1).setValue('A');
    checks.save(send);
    expect(send).toHaveBeenCalledOnce();
  });

  it('keeps blanks by default and waits for save to require them', () => {
    const { codes, checks, send, focus } = setup();
    checks.blur('codes', 0);
    expect(codes.at(0).errors).toBeNull();
    expect(codes.requestValues()).toEqual(['', '']);
    checks.save(send);
    expect(send).not.toHaveBeenCalled();
    expect(focus).toHaveBeenCalledWith('codes', 0);
    for (const code of codes.controls) {
      expect(code.getError('contract')).toBe('請填寫代碼');
      expect(code.touched).toBe(true);
    }
    codes.at(0).setValue('A');
    expect(codes.at(0).errors).toBeNull();
    codes.at(0).setValue('');
    expect(codes.at(0).getError('contract')).toBe('請填寫代碼');
    checks.reset();
    expect(codes.at(0).errors).toBeNull();
    expect(codes.at(1).errors).toBeNull();
    codes.at(0).setValue('');
    expect(codes.at(0).errors).toBeNull();
  });

  it('checks in screen order across fields, shifted rows and disabled rows', () => {
    const { title, codes, count, checks, send, focus } = setup();
    title.setValue('');
    count.setValue(0);
    codes.at(0).disable();
    const row = codes.at(1);
    row.setValue('1');
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('title', undefined);
    expect(codes.at(0).errors).toBeNull();
    expect(row.getError('contract')).toBe('代碼格式不正確');
    expect(count.getError('contract')).toBe('筆數不可小於 1');
    title.setValue('A');
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('codes', 1);
    codes.removeAt(0);
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('codes', 0);
    row.setValue('B');
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('count', undefined);
    expect(send).not.toHaveBeenCalled();
    count.setValue(1);
    checks.save(send);
    expect(send).toHaveBeenCalledOnce();
  });
});
