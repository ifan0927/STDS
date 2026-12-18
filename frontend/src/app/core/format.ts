/**
 * How values appear on screen. Every date, time and amount a screen shows
 * goes through these functions, so all screens show them the same way:
 * times in Taiwan time, whatever the time zone of the computer.
 *
 * A missing value (null or undefined) is shown as `—`, never as a made-up
 * date such as `0000-00-00`. A value that cannot be read is shown as it is,
 * so a bad value is visible instead of breaking the page.
 */

const missing = '—';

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
