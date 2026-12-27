import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup } from '@angular/forms';
import { describe, expect, it, vi } from 'vitest';
import { z } from 'zod';

import { contractChecks, generatedSchemas } from './contract-checks';
import { serverErrors, showProblemOnForm } from './problem';
import { RowList } from './row-list';

// Type-only regression test. Never invoke the invalid call at runtime.
export function requireAllFlatLabels() {
  const schema = z.object({ a: z.string(), b: z.string() });
  const form = new FormGroup({ a: new FormControl(''), b: new FormControl('') });
  // @ts-expect-error The contract also requires a label for b.
  contractChecks(schema, form.controls, { a: 'A' }, () => undefined);
}

function setup() {
  const schema = z.object({
    title: z.string().min(1),
    deposit: z
      .object({
        amount: z.number().min(1),
        receipt: z.object({ receivedDate: z.iso.date() }).optional(),
      })
      .optional(),
    newTenant: z.object({ phones: z.array(z.string().max(4)).optional() }),
  });
  TestBed.configureTestingModule({
    providers: [{ provide: generatedSchemas, useValue: new Set([schema]) }],
  });

  const amount = new FormControl(0);
  const receivedDate = new FormControl('');
  const receipt = new FormGroup({ receivedDate });
  const deposit = new FormGroup({ amount, receipt });
  const phones = new RowList(() => new FormControl('', { nonNullable: true }), true);
  phones.push(phones.createRow());
  phones.push(phones.createRow());
  phones.at(1).setValue('12345');
  const newTenant = new FormGroup({ phones });
  const title = new FormControl('');
  const form = new FormGroup({ title, deposit, newTenant });
  const focus = vi.fn();
  const send = vi.fn();
  const checks = TestBed.runInInjectionContext(() =>
    contractChecks<
      typeof schema.shape,
      'deposit.receipt.receivedDate' | 'newTenant.phones' | 'deposit.amount' | 'title'
    >(
      schema,
      form.controls,
      {
        'deposit.receipt.receivedDate': '收款日',
        'newTenant.phones': '電話',
        'deposit.amount': '押金',
        title: '標題',
      },
      focus,
    ),
  );
  return { form, checks, send, focus, amount, receivedDate, deposit, phones, newTenant, title };
}

describe('nested contract fields', () => {
  it('checks required children of optional objects and focuses in label order', () => {
    const { checks, send, focus, amount, receivedDate, phones, title } = setup();
    checks.blur('deposit.receipt.receivedDate');
    expect(receivedDate.errors).toBeNull();
    checks.save(send);
    expect(receivedDate.getError('contract')).toBe('請填寫收款日');
    expect(phones.at(1).getError('contract')).toBe('電話最多 4 字');
    expect(amount.getError('contract')).toBe('押金不可小於 1');
    expect(title.getError('contract')).toBe('請填寫標題');
    expect(focus).toHaveBeenLastCalledWith('deposit.receipt.receivedDate', undefined);

    receivedDate.setValue('2026-01-01');
    expect(receivedDate.errors).toBeNull();
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('newTenant.phones', 1);
    phones.at(1).setValue('1234');
    checks.save(send);
    expect(focus).toHaveBeenLastCalledWith('deposit.amount', undefined);
    expect(send).not.toHaveBeenCalled();
  });

  it('checks a newly added nested row on blur and clears the error on edit', () => {
    const { checks, phones } = setup();
    const row = phones.createRow();
    phones.push(row);
    row.setValue('12345');
    checks.blur('newTenant.phones', 2);
    expect(row.getError('contract')).toBe('電話最多 4 字');
    expect(phones.at(1).errors).toBeNull();
    row.setValue('123');
    expect(row.errors).toBeNull();
  });

  it('skips disabled groups on blur and save and checks them again when enabled', () => {
    const { checks, send, focus, title, deposit, newTenant, amount, phones } = setup();
    title.setValue('租約');
    deposit.disable();
    newTenant.disable();
    checks.blur('deposit.amount');
    checks.blur('newTenant.phones', 1);
    checks.save(send);
    expect(amount.errors).toBeNull();
    expect(phones.at(1).errors).toBeNull();
    expect(focus).not.toHaveBeenCalled();
    expect(send).toHaveBeenCalledOnce();

    deposit.enable();
    checks.save(send);
    expect(focus).toHaveBeenCalledWith('deposit.receipt.receivedDate', undefined);
    expect(send).toHaveBeenCalledOnce();
  });

  it.each([
    ['contract', 'unknown'],
    ['form', 'amount'],
    ['contract', 'deposit.unknown'],
    ['form', 'deposit.amount'],
  ])('reports the full path at setup when missing from the %s', (source, path) => {
    const schema = z.object({ amount: z.number(), deposit: z.object({ amount: z.number() }) });
    TestBed.configureTestingModule({
      providers: [{ provide: generatedSchemas, useValue: new Set([schema]) }],
    });
    const form = new FormGroup({
      unknown: new FormControl(1),
      deposit: new FormGroup({ unknown: new FormControl(1) }),
    });
    expect(() =>
      TestBed.runInInjectionContext(() =>
        contractChecks<typeof schema.shape, typeof path>(
          schema,
          form.controls,
          { [path]: '押金' },
          vi.fn(),
        ),
      ),
    ).toThrow(`Unknown ${source} field: ${path}`);
  });
});

describe('nested backend errors', () => {
  it('maps a submitted phone index to the visible row after a blank row', () => {
    const { form, phones } = setup();
    expect(phones.requestValues()).toEqual(['12345']);
    const alerts = showProblemOnForm(form, {
      message: '儲存失敗',
      fieldErrors: [{ field: 'newTenant.phones[0]', message: '電話重複' }],
    });
    expect(alerts).toEqual(['儲存失敗']);
    expect(serverErrors(phones.at(0))).toEqual([]);
    expect(serverErrors(phones.at(1))).toEqual(['電話重複']);
    expect(phones.at(1).touched).toBe(true);
  });

  it('shows the original message on the nested date control', () => {
    const { form, receivedDate } = setup();
    const alerts = showProblemOnForm(form, {
      message: '儲存失敗',
      fieldErrors: [{ field: 'deposit.receipt.receivedDate', message: '日期有誤' }],
    });
    expect(alerts).toEqual(['儲存失敗']);
    expect(serverErrors(receivedDate)).toEqual(['日期有誤']);
    expect(receivedDate.touched).toBe(true);
  });

  it('keeps disabled and unknown nested field messages above the form', () => {
    const { form, receivedDate } = setup();
    receivedDate.disable();
    const alerts = showProblemOnForm(form, {
      message: '儲存失敗',
      fieldErrors: [
        { field: 'deposit.receipt.receivedDate', message: '日期有誤' },
        { field: 'deposit.receipt.other', message: '其他錯誤' },
      ],
    });
    expect(alerts).toEqual(['儲存失敗', '日期有誤', '其他錯誤']);
    expect(serverErrors(receivedDate)).toEqual([]);
  });
});
