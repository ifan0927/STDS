import { formatArea, formatDate, formatDateTime, formatMoney } from './format';

describe('formatDateTime', () => {
  it('shows a timestamp in Taiwan time, to the minute', () => {
    expect(formatDateTime('2026-12-18T03:35:59Z')).toBe('2026-12-18 11:35');
  });

  it('moves to the next day when Taiwan has passed midnight', () => {
    expect(formatDateTime('2026-12-31T16:05:00Z')).toBe('2027-01-01 00:05');
  });

  it('reads timestamps with an offset', () => {
    expect(formatDateTime('2026-12-18T11:35:00+08:00')).toBe('2026-12-18 11:35');
  });

  it('shows a value that is not a timestamp as it is', () => {
    expect(formatDateTime('not a date')).toBe('not a date');
  });

  it('shows a missing timestamp as —', () => {
    expect(formatDateTime(null)).toBe('—');
    expect(formatDateTime(undefined)).toBe('—');
  });
});

describe('formatDate', () => {
  it('shows a calendar date with dashes', () => {
    expect(formatDate('2026-12-18')).toBe('2026-12-18');
  });

  it('keeps the first day of a month, whatever the time zone of the computer', () => {
    // Read as UTC midnight, this would be the day before west of UTC.
    expect(formatDate('2027-01-01')).toBe('2027-01-01');
  });

  describe('on a computer west of UTC', () => {
    // Node reads TZ again whenever it changes; unstubAllEnvs restores it.
    beforeEach(() => vi.stubEnv('TZ', 'America/Los_Angeles'));
    afterEach(() => vi.unstubAllEnvs());

    it('keeps the date, which new Date() would move to the day before', () => {
      // The time zone took effect: read as UTC midnight, it is 31 December here.
      expect(new Date('2027-01-01').getDate()).toBe(31);
      expect(formatDate('2027-01-01')).toBe('2027-01-01');
    });
  });

  it('shows a value that is not a calendar date as it is', () => {
    expect(formatDate('2026-02-30')).toBe('2026-02-30');
    expect(formatDate('not a date')).toBe('not a date');
  });

  it('shows a missing date as —', () => {
    expect(formatDate(null)).toBe('—');
    expect(formatDate(undefined)).toBe('—');
  });
});

describe('formatMoney', () => {
  it('shows whole NT dollars with a $ and thousands separators', () => {
    expect(formatMoney(12000)).toBe('$12,000');
    expect(formatMoney(1234567)).toBe('$1,234,567');
  });

  it('shows zero as $0', () => {
    expect(formatMoney(0)).toBe('$0');
  });

  it('shows minus zero as $0, without a sign', () => {
    expect(formatMoney(-0)).toBe('$0');
  });

  it('puts the minus sign before the $', () => {
    expect(formatMoney(-500)).toBe('-$500');
    expect(formatMoney(-12000)).toBe('-$12,000');
  });

  it('shows a number that is not a whole amount as it is', () => {
    expect(formatMoney(12.5)).toBe('12.5');
    expect(formatMoney(Number.NaN)).toBe('NaN');
    expect(formatMoney(Number.POSITIVE_INFINITY)).toBe('Infinity');
  });

  it('shows a missing amount as —', () => {
    expect(formatMoney(null)).toBe('—');
    expect(formatMoney(undefined)).toBe('—');
  });
});

describe('formatArea', () => {
  it('shows 0.01 坪 units as 坪 with up to two decimals', () => {
    expect(formatArea(825)).toBe('8.25 坪');
    expect(formatArea(805)).toBe('8.05 坪');
    expect(formatArea(1)).toBe('0.01 坪');
  });

  it('drops trailing zeros', () => {
    expect(formatArea(750)).toBe('7.5 坪');
    expect(formatArea(1200)).toBe('12 坪');
  });

  it('shows a number that is not a positive whole count as it is', () => {
    expect(formatArea(0)).toBe('0');
    expect(formatArea(-50)).toBe('-50');
    expect(formatArea(8.5)).toBe('8.5');
  });

  it('shows a missing area as —', () => {
    expect(formatArea(undefined)).toBe('—');
    expect(formatArea(null)).toBe('—');
  });
});
