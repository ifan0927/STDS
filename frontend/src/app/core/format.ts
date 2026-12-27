/**
 * How values appear on screen. Every date, time and amount a screen shows
 * goes through these functions, so all screens show them the same way:
 * times in Taiwan time, whatever the time zone of the computer.
 *
 * A missing value (null or undefined) is shown as `—`, never as a made-up
 * date such as `0000-00-00`. A value that cannot be read is shown as it is,
 * so a bad value is visible instead of breaking the page.
 */

/** What a screen shows for a value that was not filled in. */
export const missing = '—';

const taiwanTime = new Intl.DateTimeFormat('zh-TW', {
  timeZone: 'Asia/Taipei',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

// Thousands separators only: amounts are whole NT dollars.
const wholeDollars = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 });

/**
 * A timestamp from the API (ISO 8601, e.g. `2026-12-18T03:35:00Z`) as
 * `2026-12-18 11:35`.
 */
export function formatDateTime(iso: string | null | undefined): string {
  if (iso == null) {
    return missing;
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  // Built from the parts: browsers differ in the separators they put
  // between them (some use a thin space before the time).
  const parts = new Map(taiwanTime.formatToParts(date).map((p) => [p.type, p.value]));
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.get(type) ?? '';
  return `${part('year')}-${part('month')}-${part('day')} ${part('hour')}:${part('minute')}`;
}

/**
 * A calendar date from the API (contract `format: date`, `YYYY-MM-DD`) as
 * `2026-12-18`.
 *
 * The API's form is already the screen's form, so the value is shown as it
 * is. It is deliberately not read with `new Date()`: that takes a date
 * without a time as UTC midnight, which another time zone can show as the
 * day before. Screens still call this, so a later change to how dates look
 * happens here.
 */
export function formatDate(value: string | null | undefined): string {
  return value ?? missing;
}

/**
 * An amount from the API (an integer of whole NT dollars) as `$12,000`,
 * `-$500` or `$0`. A number that is not a whole amount is shown as it is.
 */
export function formatMoney(amount: number | null | undefined): string {
  if (amount == null) {
    return missing;
  }
  if (!Number.isInteger(amount)) {
    return String(amount);
  }
  // The sign goes before the `$`; `amount < 0` is false for -0, which
  // shows as `$0`.
  const sign = amount < 0 ? '-' : '';
  return `${sign}$${wholeDollars.format(Math.abs(amount))}`;
}

// The product is an integer scaled by the combined decimal places of both inputs.
export function formatRentPreview(product: bigint, places: number) {
  const sign = product < 0n ? '-' : '';
  const digits = (product < 0n ? -product : product).toString().padStart(places + 1, '0');
  const point = digits.length - places;
  const whole = wholeDollars.format(BigInt(digits.slice(0, point)));
  const fraction = digits.slice(point).replace(/0+$/, '');
  return {
    amount: `${sign}$${whole}${fraction ? '.' + fraction : ''}`,
    fractional: !!fraction,
  };
}

export function formatAreaLimit(hundredths: number): string {
  return new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 }).format(hundredths / 100);
}

/**
 * An area from the API (an integer in 0.01 坪, e.g. `825`) as `8.25 坪`,
 * without trailing zeros (`750` is `7.5 坪`, `1200` is `12 坪`). A number
 * that is not a positive whole count is shown as it is.
 */
export function formatArea(hundredths: number | null | undefined): string {
  if (hundredths == null) {
    return missing;
  }
  if (!Number.isInteger(hundredths) || hundredths <= 0) {
    return String(hundredths);
  }
  const whole = Math.floor(hundredths / 100);
  const fraction = String(hundredths % 100)
    .padStart(2, '0')
    .replace(/0+$/, '');
  return `${whole}${fraction ? '.' + fraction : ''} 坪`;
}

// Date pickers use local calendar components. Never convert a date-only value to UTC.
export function pickerDate(value?: string): Date | null {
  if (!value) return null;
  const [year, month, day] = value.split('-').map(Number);
  const date = new Date();
  date.setFullYear(year, month - 1, day);
  date.setHours(0, 0, 0, 0);
  return date;
}

export function calendarDate(date: Date): string {
  const year = String(date.getFullYear()).padStart(4, '0');
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

// Empty text clears the selection. A partial date should leave it alone while typing.
export function typedPickerDate(text: string): Date | null | undefined {
  if (!text) return null;
  const separated = /^(\d{4})([-/])(\d{1,2})\2(\d{1,2})$/.exec(text);
  const compact = /^(\d{4})(\d{2})(\d{2})$/.exec(text);
  if (!separated && !compact) return undefined;
  const [year, month, day] = separated
    ? [separated[1], separated[3], separated[4]]
    : compact!.slice(1);
  const iso = [year, month.padStart(2, '0'), day.padStart(2, '0')].join('-');
  const date = pickerDate(iso);
  return date && calendarDate(date) === iso ? date : undefined;
}

export function afterToday(date: Date): boolean {
  const parts = new Map(taiwanTime.formatToParts(new Date()).map((p) => [p.type, p.value]));
  const today = [parts.get('year'), parts.get('month'), parts.get('day')].join('-');
  return calendarDate(date) > today;
}
