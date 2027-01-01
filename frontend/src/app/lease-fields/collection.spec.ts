import { AdjustChargeBody } from '../api/generated/zod/index.zod';
import { type Charge, Collection, dueStatus, adjustmentAmount } from './collection';

const rent: Charge = {
  id: 'rent',
  item: '租金',
  period: '2026-12',
  due: '2026-12-31',
  amount: 6000,
  original: 6000,
  paid: 200,
  settled: false,
};
const deposit: Charge = {
  ...rent,
  id: 'deposit',
  item: '押金',
  period: '',
  amount: 11600,
  original: 11600,
  paid: 0,
};
const next = { ...rent, id: 'next', period: '2027-01', due: '2027-01-31' };

describe('Collection', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T04:00:00Z'));
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('defaults to transfer at Taipei noon and selects only overdue and due balances', () => {
    const form = new Collection([{ ...rent, due: '2026-11-09' }, deposit, next]);
    expect(form.date).toBe('2026-12-31');
    expect(form.method).toBe('匯款');
    expect(form.rows.map((row) => [row.days, row.checked, row.value])).toEqual([
      [52, true, '5800'],
      [0, true, '11600'],
      [-31, false, '5800'],
    ]);
    expect(form.total).toBe(17400);
    expect(form.submit()).toBeNull();
  });

  it('changes the date and selects newly due charges at Taipei midnight', () => {
    const tomorrow = { ...next, due: '2027-01-01' };
    vi.setSystemTime(new Date('2026-12-31T15:59:59.999Z'));
    const before = new Collection([tomorrow]);
    expect(before.date).toBe('2026-12-31');
    expect(before.rows[0].checked).toBe(false);
    vi.setSystemTime(new Date('2026-12-31T16:00:00Z'));
    const after = new Collection([tomorrow]);
    expect(after.date).toBe('2027-01-01');
    expect(after.rows[0].checked).toBe(true);
  });

  it('validates the receipt date against Taipei today just after midnight', () => {
    vi.setSystemTime(new Date('2026-12-31T16:30:00Z'));
    const form = new Collection([rent]);
    form.date = '2027-01-01';
    expect(form.dateError).toBe('');
    form.date = '2027-01-02';
    expect(form.dateError).toBe('收款日期不可晚於今天');
  });

  it('keeps outstanding charges in order and exposes one more period per count increment', () => {
    const overdue = { ...rent, period: '2026-11', due: '2026-11-30' };
    const feb = { ...rent, period: '2027-02', due: '2027-02-28' };
    const mar = { ...rent, period: '2027-03', due: '2027-03-31' };
    const form = new Collection([
      { ...deposit, settled: true },
      { ...rent, paid: 6000 },
      overdue,
      rent,
      next,
      feb,
      mar,
    ]);
    const listed = () => form.rows.slice(0, form.count).map((row) => row.charge);
    expect(form.count).toBe(3);
    expect(listed()).toEqual([overdue, rent, next]);
    form.count++;
    expect(listed()).toEqual([overdue, rent, next, feb]);
    form.count++;
    expect(listed()).toEqual([overdue, rent, next, feb, mar]);
  });

  it('reveals a deposit before same-day rent even when the rent comes first in the input', () => {
    const feb = { ...rent, id: 'feb', period: '2027-02', due: '2027-02-28' };
    const laterDeposit = { ...deposit, due: feb.due };
    const form = new Collection([rent, next, feb, laterDeposit]);
    const listed = () => form.rows.slice(0, form.count).map((row) => row.charge);
    expect(listed()).toEqual([rent, next]);
    form.count++;
    expect(listed()).toEqual([rent, next, laterDeposit]);
    form.count++;
    expect(listed()).toEqual([rent, next, laterDeposit, feb]);
  });

  it('refreshes a grouped amount equal to the previous balance on reload', () => {
    const form = new Collection([rent]);
    expect(form.rows[0].remaining).toBe(5800);
    form.rows[0].edit('5,800');
    const updated = new Collection([{ ...rent, paid: 700 }], form);
    expect(updated.rows[0].value).toBe('5300');
  });

  it('retains edits but excludes unchecked amounts from totals and validation', () => {
    const form = new Collection([deposit, rent]);
    const row = form.rows[1];
    row.edit('5000');
    expect(form.total).toBe(16600);
    row.edit(row.value, false);
    expect(row.value).toBe('5000');
    expect(form.total).toBe(11600);
    row.edit(row.value, true);
    expect(row.value).toBe('5000');
    expect(form.total).toBe(16600);
    row.edit('');
    expect(row.error).toBe('請填寫金額');
    row.edit(row.value, false);
    expect(row.error).toBe('');
    expect(form.submit()).toBeNull();
    row.edit(row.value, true);
    expect(row.value).toBe('');
    expect(form.submit()).toBe('amount-1');
  });

  it('shows only the maximum for the last unpaid rent by due date', () => {
    const form = new Collection([
      rent,
      { ...rent, due: '2026-11-30' },
      { ...deposit, due: next.due },
      { ...next, paid: next.amount },
      { ...next, settled: true },
    ]);
    form.rows[0].edit('6000');
    expect(form.rows[0].error).toBe('最多可收 $5,800');
    expect(form.submit()).toBe('amount-0');
  });

  it('accepts full-width digits and grouped thousands but rejects malformed grouping', () => {
    const form = new Collection([rent]);
    const row = form.rows[0];
    for (const value of ['５８００', '5,800']) {
      row.edit(value);
      expect(row.error).toBe('');
      expect(form.total).toBe(5800);
      expect(row.shortfall).toBe(0);
    }
    row.edit('５,０００');
    expect(row.shortfall).toBe(800);
    for (const value of ['5,80', '5800.', '５８００．']) {
      row.edit(value);
      expect(row.error).toBe('金額須為大於 0 的整數');
    }
  });

  it('excludes a checked row with an amount error from the total', () => {
    const form = new Collection([deposit, rent, next]);
    form.rows[1].edit('6,000');
    expect(form.rows[1].error).toBe('最多可收 $5,800，超出的 $200 請另記於下一期');
    expect(form.total).toBe(11600);
  });

  it.each([
    [rent, '', '請填寫金額'],
    [rent, '0', '金額須為大於 0 的整數'],
    [rent, '-1', '金額須為大於 0 的整數'],
    [rent, '1.5', '金額須為大於 0 的整數'],
    [rent, '6000', '最多可收 $5,800，超出的 $200 請另記於下一期'],
    [deposit, '11601', '最多可收 $11,600'],
  ] as const)('targets the invalid amount for %o with input "%s"', (charge, value, message) => {
    const overdue = { ...rent, period: '2026-11', due: '2026-11-30' };
    const form = new Collection([overdue, charge, next]);
    expect(form.rows[0].checked).toBe(true);
    expect(form.rows[0].error).toBe('');
    expect(form.rows[1].charge).toBe(charge);
    form.rows[1].edit(value);
    expect(form.rows[1].error).toBe(message);
    expect(form.submit()).toBe('amount-1');
    expect(form.attempted).toBe(true);
  });

  it.each([
    ['', '請填寫收款日期'],
    ['2027-01-01', '收款日期不可晚於今天'],
  ])('targets the invalid receipt date "%s"', (date, message) => {
    const form = new Collection([rent]);
    form.date = date;
    expect(form.dateError).toBe(message);
    expect(form.submit()).toBe('received');
  });

  it('targets charge selection when nothing is checked', () => {
    const form = new Collection([rent]);
    form.rows[0].edit('5800', false);
    expect(form.submit()).toBe('select-charge');
  });

  it('targets the first invalid amount before later amounts and the date', () => {
    const form = new Collection([deposit, rent]);
    form.rows[0].edit('');
    form.rows[1].edit('0');
    form.date = '';
    expect(form.submit()).toBe('amount-0');
  });
});

describe('dueStatus', () => {
  it.each([
    [-1, '未到期', 'default'],
    [0, '今日到期', 'warning'],
    [30, '逾期 30 天', 'warning'],
    [31, '逾期 31 天', 'error'],
    [52, '逾期 52 天', 'error'],
  ] as const)('labels and colors day %i', (days, text, color) => {
    expect(dueStatus(days)).toEqual({ text, color });
  });
});

describe('adjustmentAmount', () => {
  const valid = (text: string) =>
    AdjustChargeBody.safeParse({ amount: adjustmentAmount(text) }).success;
  it('accepts nonnegative safe integers written in digits', () => {
    expect(valid('0')).toBe(true);
    expect(valid('5800')).toBe(true);
    for (const value of ['', '-1', '1.5', '1e3', '9007199254740992']) {
      expect(valid(value)).toBe(false);
    }
  });
});
