import { formatDateTime } from './format';

describe('formatDateTime', () => {
  it('shows a timestamp in Taiwan time, to the minute', () => {
    expect(formatDateTime('2026-12-18T03:35:59Z')).toBe('2026/12/18 11:35');
  });

  it('moves to the next day when Taiwan has passed midnight', () => {
    expect(formatDateTime('2026-12-31T16:05:00Z')).toBe('2027/01/01 00:05');
  });

  it('reads timestamps with an offset', () => {
    expect(formatDateTime('2026-12-18T11:35:00+08:00')).toBe('2026/12/18 11:35');
  });

  it('shows a value that is not a timestamp as it is', () => {
    expect(formatDateTime('not a date')).toBe('not a date');
  });
});
