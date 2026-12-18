import { atMost, lastPageIfPastEnd, oneOf, toUrlParams, wholeNumber } from './list-query';

describe('wholeNumber', () => {
  it('reads a whole number in range, the limits included', () => {
    expect(wholeNumber('1', 1, 100)).toBe(1);
    expect(wholeNumber('42', 1, 100)).toBe(42);
    expect(wholeNumber('100', 1, 100)).toBe(100);
  });

  it('reads a negative number when the range allows it', () => {
    expect(wholeNumber('-3', -5, 5)).toBe(-3);
  });

  // The backend (Go's strconv.ParseInt) reads these too, so a link that
  // works there must not fall back to the default here.
  it('reads a number with a sign or leading zeros, as the backend does', () => {
    expect(wholeNumber('+2', 1, 100)).toBe(2);
    expect(wholeNumber('007', 1, 100)).toBe(7);
    expect(wholeNumber('+0', 0, 100)).toBe(0);
    expect(wholeNumber('-0', 0, 100)).toBe(0);
  });

  it('is null past the numbers it can hold exactly', () => {
    // 2^53 + 1: Number() would read it as 2^53, a different number.
    expect(wholeNumber('9007199254740993', 0, Number.MAX_VALUE)).toBeNull();
  });

  it.each([
    ['missing', undefined],
    ['below the range', '0'],
    ['below the range with a plus sign', '+0'],
    ['below the range with a minus sign', '-0'],
    ['above the range', '101'],
    ['a fraction', '1.5'],
    ['not a number', 'two'],
    ['empty', ''],
    // Number() reads each of these as a whole number; the backend refuses them.
    ['hexadecimal', '0x10'],
    ['in exponent notation', '1e2'],
    ['with a decimal point', '2.0'],
    ['with spaces around it', ' 2 '],
    ['a fraction that rounds to a whole number', '2.0000000000000001'],
    ['repeated', ['2', '2']],
  ])('is null when %s', (_, value) => {
    expect(wholeNumber(value, 1, 100)).toBeNull();
  });
});

describe('atMost', () => {
  it('reads a text up to the longest length allowed', () => {
    expect(atMost('', 3)).toBe('');
    expect(atMost('abc', 3)).toBe('abc');
  });

  it.each([
    ['missing', undefined],
    ['longer than allowed', 'abcd'],
    // As an array, its length would be the number of values.
    ['repeated', ['a', 'b']],
  ])('is null when %s', (_, value) => {
    expect(atMost(value, 3)).toBeNull();
  });
});

describe('oneOf', () => {
  const sorts = ['email', '-email'] as const;

  it('reads an allowed value', () => {
    expect(oneOf('-email', sorts)).toBe('-email');
  });

  it.each([
    ['missing', undefined],
    ['not allowed', 'password'],
    ['repeated', ['email', 'email']],
  ])('is null when %s', (_, value) => {
    expect(oneOf(value, sorts)).toBeNull();
  });
});

describe('toUrlParams', () => {
  const defaults = { page: 1, sort: 'email', q: '', status: null as string | null };

  it('leaves out every value that is the default', () => {
    expect(toUrlParams(defaults, defaults)).toEqual({});
  });

  it('keeps every value that differs from the default', () => {
    // Typed as a whole query, as a list's query is: T comes from `query` alone.
    const query: typeof defaults = { page: 2, sort: 'email', q: 'amy', status: 'active' };
    expect(toUrlParams(query, defaults)).toEqual({
      page: 2,
      q: 'amy',
      status: 'active',
    });
  });

  it('takes only values it can write as one parameter', () => {
    const dates = { from: new Date(0) };
    const tags = { tags: ['a'] };
    // Checked by the type checker (npm run typecheck): each line must not compile.
    // @ts-expect-error -- a Date is never !== equal to another, so it would always be written.
    expect(toUrlParams(dates, dates)).toEqual({});
    // @ts-expect-error -- an array would become a repeated parameter.
    expect(toUrlParams(tags, tags)).toEqual({});
  });

  it('takes only a query whose every field has a value and a default', () => {
    const search: { q?: string } = { q: 'Amy' };
    // Checked by the type checker (npm run typecheck): each line must not compile.
    // @ts-expect-error -- q has no default, so it would be dropped from the URL.
    expect(toUrlParams({ page: 2, q: 'Amy' }, { page: 1 })).toEqual({ page: 2 });
    // @ts-expect-error -- an optional field may be undefined, which is no parameter.
    expect(toUrlParams(search, search)).toEqual({});
  });
});

describe('lastPageIfPastEnd', () => {
  const page2 = { page: 2, pageSize: 20 };

  it('goes to the new last page when the page is past the end of a list with rows', () => {
    expect(lastPageIfPastEnd(page2, { items: [], total: 20 })).toBe(1);
    expect(lastPageIfPastEnd({ page: 5, pageSize: 20 }, { items: [], total: 41 })).toBe(3);
  });

  it('stays when the list has no rows at all', () => {
    expect(lastPageIfPastEnd(page2, { items: [], total: 0 })).toBeNull();
  });

  it('stays when the page has rows', () => {
    expect(lastPageIfPastEnd(page2, { items: ['Bob'], total: 21 })).toBeNull();
  });

  it('stays on an empty page that is not past the end', () => {
    expect(lastPageIfPastEnd(page2, { items: [], total: 21 })).toBeNull();
  });
});
