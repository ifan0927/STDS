/**
 * How values appear on screen. Every date and time a screen shows goes
 * through these functions, so all screens show them the same way: in
 * Taiwan time, whatever the time zone of the computer.
 */

const taiwanTime = new Intl.DateTimeFormat('zh-TW', {
  timeZone: 'Asia/Taipei',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

/**
 * A timestamp from the API (ISO 8601, e.g. `2026-12-18T03:35:00Z`) as
 * `2026/12/18 11:35`. A value that is not a timestamp is shown as it is,
 * so a bad value is visible instead of breaking the page.
 */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  // Built from the parts: browsers differ in the separators they put
  // between them (some use a thin space before the time).
  const parts = new Map(taiwanTime.formatToParts(date).map((p) => [p.type, p.value]));
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.get(type) ?? '';
  return `${part('year')}/${part('month')}/${part('day')} ${part('hour')}:${part('minute')}`;
}
