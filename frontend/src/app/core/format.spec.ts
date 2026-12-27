import {
  afterToday,
  calendarDate,
  pickerDate,
  typedPickerDate,
  formatArea,
  formatDate,
  formatDateTime,
  formatMoney,
} from './format';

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

describe.each([
  ['UTC', 0],
  ['Asia/Taipei', -480],
] as const)('calendar dates in %s', (zone, offset) => {
  beforeEach(() => vi.stubEnv('TZ', zone));
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllEnvs();
  });

  it('round trips a local midnight without shifting the calendar day', () => {
    const date = pickerDate('2024-02-29')!;
    expect(date.getTimezoneOffset()).toBe(offset);
    expect(date).toEqual(new Date(2024, 1, 29));
    expect(calendarDate(date)).toBe('2024-02-29');
    expect(pickerDate()).toBeNull();
  });

  it('distinguishes cleared text from an unfinished date', () => {
    expect(typedPickerDate('')).toBeNull();
    expect(typedPickerDate('2026-11-')).toBeUndefined();
    expect(typedPickerDate('2026-02-29')).toBeUndefined();
    expect(typedPickerDate('2026-11-01')).toEqual(new Date(2026, 10, 1));
  });

  it.each(['1985-01-01', '1985-1-1', '1985/1/1', '19850101'])(
    'normalizes %s as a calendar date',
    (text) => {
      expect(calendarDate(typedPickerDate(text)!)).toBe('1985-01-01');
    },
  );

  it.each(['1985-02-30', '74-01-01', '19850229', '1985/13/1', '1985-0-1', '1985/1-1'])(
    'rejects %s without rolling over or inferring a year',
    (text) => {
      expect(typedPickerDate(text)).toBeUndefined();
    },
  );

  it('changes the cutoff exactly at Taiwan midnight', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T15:59:59.999Z'));
    expect(afterToday(new Date(2026, 11, 31))).toBe(false);
    expect(afterToday(new Date(2027, 0, 1))).toBe(true);
    vi.setSystemTime(new Date('2026-12-31T16:00:00.000Z'));
    expect(afterToday(new Date(2027, 0, 1))).toBe(false);
    expect(afterToday(new Date(2027, 0, 2))).toBe(true);
  });
});
