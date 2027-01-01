import { formatMoney } from '../core/format';
import { parse } from '../core/room-decimal';
import { taipeiToday } from './deposit-fields-model';

export interface Charge {
  id: string;
  item: string;
  period: string;
  due: string;
  amount: number;
  original: number;
  paid: number;
  settled: boolean;
}

export function balance(charge: Charge) {
  return charge.settled ? 0 : charge.amount - charge.paid;
}

export function dueStatus(days: number) {
  if (days < 0) return { text: '未到期', color: 'default' as const };
  return {
    text: days ? `逾期 ${days} 天` : '今日到期',
    color: days > 30 ? ('error' as const) : ('warning' as const),
  };
}

export class CollectionAmount {
  readonly remaining: number;
  readonly days: number;
  checked: boolean;
  value: string;
  settle = false;
  touched = false;
  submitted = false;

  constructor(
    readonly charge: Charge,
    private readonly hasLaterRent = false,
  ) {
    this.remaining = balance(charge);
    this.days = (Date.parse(taipeiToday()) - Date.parse(charge.due)) / 86400000;
    this.checked = this.days >= 0;
    this.value = String(this.remaining);
  }

  get amount() {
    const parsed = parse(this.value);
    return parsed && !/[.．]/.test(this.value) && parsed.value > 0 ? parsed.value : 0;
  }

  get error() {
    if (!this.checked) return '';
    if (!this.value) return '請填寫金額';
    const amount = this.amount;
    if (!amount) return '金額須為大於 0 的整數';
    const excess = amount - this.remaining;
    if (excess <= 0) return '';
    const max = '最多可收 ' + formatMoney(this.remaining);
    return this.charge.period && this.hasLaterRent
      ? max + '，超出的 ' + formatMoney(excess) + ' 請另記於下一期'
      : max;
  }

  get shortfall() {
    return this.checked && !this.error ? this.remaining - this.amount : 0;
  }

  restore(previous: CollectionAmount) {
    this.checked = previous.checked;
    this.touched = previous.touched;
    this.submitted = previous.submitted;
    if (previous.submitted || previous.amount !== previous.remaining) this.value = previous.value;
    this.settle = previous.settle && this.shortfall > 0;
  }

  edit(value: string, checked = this.checked) {
    this.value = value;
    this.checked = checked;
    if (!this.shortfall) this.settle = false;
  }
}

export class Collection {
  readonly rows: CollectionAmount[];
  readonly advanceOnly: boolean;
  count: number;
  method = '匯款';
  date = taipeiToday();
  dateTouched = false;
  attempted = false;

  constructor(charges: Charge[], previous?: Collection) {
    const unpaidRent = charges.filter((charge) => charge.period && balance(charge) > 0);
    const rows = charges.filter(balance).map(
      (charge) =>
        new CollectionAmount(
          charge,
          unpaidRent.some((rent) => rent.due > charge.due),
        ),
    );

    const future = rows.filter((row) => row.days < 0);
    const nearest = Math.max(...future.map((row) => row.days));
    this.advanceOnly = future.length === rows.length;
    const visible = rows.filter((row) => row.days >= 0 || row.days === nearest);
    const later = future
      .filter((row) => row.days !== nearest)
      .sort((a, b) => b.days - a.days || Number(!!a.charge.period) - Number(!!b.charge.period));
    this.rows = [...visible, ...later];
    this.count = visible.length;

    if (previous) {
      this.method = previous.method;
      this.date = previous.date;
      this.dateTouched = previous.dateTouched;
      this.attempted = previous.attempted;
      const byId = new Map(previous.rows.map((row) => [row.charge.id, row]));
      const shown = new Set(previous.rows.slice(0, previous.count));
      this.rows.forEach((row, index) => {
        const old = byId.get(row.charge.id);
        if (!old) return;
        row.restore(old);
        if (shown.has(old)) {
          this.count = Math.max(this.count, index + 1);
        }
      });
    }
  }

  get selected() {
    return this.rows.filter((row) => row.checked);
  }

  get total() {
    return this.selected.reduce((total, row) => total + (row.error ? 0 : row.amount), 0);
  }

  get dateError() {
    if (!this.date) return '請填寫收款日期';
    return this.date > taipeiToday() ? '收款日期不可晚於今天' : '';
  }

  submit() {
    this.attempted = true;
    if (!this.selected.length) return 'select-charge';
    const first = this.rows.findIndex((row) => row.error);
    if (first >= 0) return 'amount-' + first;
    return this.dateError ? 'received' : null;
  }
}

export function adjustmentAmount(text: string) {
  if (!text.trim()) return null;
  // Preserve invalid decimal notation for the contract check even for "1.0".
  return /[.．]/.test(text) ? NaN : (parse(text)?.value ?? NaN);
}
