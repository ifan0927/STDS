import { atMost, lastPageIfPastEnd, oneOf, toUrlParams, wholeNumber } from './list-query';

describe('wholeNumber', () => {
  it('reads a whole number in range, the limits included', () => {
    expect(wholeNumber('1', 1, 100)).toBe(1);
    expect(wholeNumber('42', 1, 100)).toBe(42);
    expect(wholeNumber('100', 1, 100)).toBe(100);
  });

  it.each([
    ['missing', undefined],
    ['below the range', '0'],
    ['above the range', '101'],
    ['a fraction', '1.5'],
    ['not a number', 'two'],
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
    expect(toUrlParams({ page: 2, sort: 'email', q: 'amy', status: 'active' }, defaults)).toEqual({
      page: 2,
      q: 'amy',
      status: 'active',
    });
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
