import type { ZodType } from 'zod';
import { Params } from '@angular/router';

/**
 * Reading and writing a list's state in the URL's query parameters
 * (`?page=2&sort=-createdAt&q=amy`), so a refresh, the back button, or a
 * shared link shows the same list.
 *
 * Each list reads every parameter with the readers below and falls back to
 * the contract's default when they give null: a value the contract does not
 * allow would make the backend refuse the whole list. A repeated parameter
 * (`?q=a&q=b`) is a bad value like any other: which one was meant is
 * unknown.
 */

/**
 * A query parameter as the router hands it over: absent, a string, or an
 * array when the name repeats (`?q=a&q=b`).
 */
export type UrlValue = string | string[] | undefined;

/**
 * A whole number from `min` to `max`, written as decimal digits with an
 * optional `+` or `-` in front (`+2`, `007`), or null.
 *
 * This is the syntax the backend reads (Go's strconv.ParseInt in base 10),
 * so a link the backend would take is not reset to the default here.
 * Number() alone would also take `0x10`, `1e2`, `2.0` and ` 2 `, which the
 * backend refuses.
 */
export function wholeNumber(value: UrlValue, min: number, max: number): number | null {
  const text = single(value);
  if (text === undefined || !/^[+-]?\d+$/.test(text)) {
    return null;
  }
  // `-0` is 0 to the backend; `+ 0` turns Number's -0 into 0, so a caller
  // never gets a -0 (it prints as 0 but differs under Object.is).
  const n = Number(text) + 0;
  // Past 2^53 a number is no longer exact: `9007199254740993` would read as
  // ...992, a different number than the one in the URL.
  return Number.isSafeInteger(n) && n >= min && n <= max ? n : null;
}

/**
 * A text of at most `max` UTF-16 units, like an input's maxlength, or null.
 * The backend counts characters, never more than that, so it accepts
 * whatever passes here.
 */
export function atMost(value: UrlValue, max: number): string | null {
  const text = single(value);
  return text !== undefined && text.length <= max ? text : null;
}

/** One of the `allowed` values (e.g. a contract enum's values), or null. */
export function oneOf<T extends string>(value: UrlValue, allowed: readonly T[]): T | null {
  const text = single(value);
  return allowed.find((item) => item === text) ?? null;
}

/**
 * A value toUrlParams can put in the URL: one parameter the router writes
 * as it is, and that `!==` compares by value. (An array would become a
 * repeated parameter, and a date or an object would always differ.)
 */
export type UrlParamValue = string | number | boolean | null;

/**
 * The query parameters for the URL: each field of `query` that differs
 * from `defaults`. Defaults are left out to keep links short.
 *
 * A field must not use `null` as a non-default value when its default is
 * not `null` (e.g. default `status: 'active'`, and `null` meaning 全部):
 * the router drops a `null` parameter, so the URL would read back as the
 * default. Encoding such a value is left to the first list that needs it.
 */
// A mapped type, not Record<string, UrlParamValue>: an interface such as
// UserListQuery has no index signature, so it would not match a Record.
// `-?` makes an optional field (`q?: string`, so possibly undefined) fail:
// every field must have a value to compare. NoInfer takes T from `query`
// alone, so `defaults` must have every field of it; the loop walks the keys
// of `defaults`, and a field it lacks would be dropped without a word.
export function toUrlParams<T extends { [K in keyof T]-?: UrlParamValue }>(
  query: T,
  defaults: NoInfer<T>,
): Params {
  const params: Params = {};
  for (const key of Object.keys(defaults) as (keyof T & string)[]) {
    if (query[key] !== defaults[key]) {
      params[key] = query[key];
    }
  }
  return params;
}

/**
 * The page to show instead when the loaded page is past the end of a list
 * that has rows: the new last page. This happens e.g. after deactivating
 * the only person on the last page of a filtered list. null to stay: the
 * page has rows, or the list has none at all (then its empty text is right).
 *
 * The page goes there with `replaceUrl`, so Back does not return to the
 * empty page.
 */
export function lastPageIfPastEnd(
  query: { page: number; pageSize: number },
  loaded: { items: readonly unknown[]; total: number },
): number | null {
  const lastPage = Math.ceil(loaded.total / query.pageSize);
  return loaded.items.length === 0 && loaded.total > 0 && query.page > lastPage ? lastPage : null;
}

// The readers each check one string (`atMost` would measure an array).
function single(value: UrlValue): string | undefined {
  return typeof value === 'string' ? value : undefined;
}

/** Validate a query parameter before forwarding it to the generated client. */
export function checkedQueryParam<T>(value: UrlValue, schema: ZodType<T>): T | undefined {
  return schema.safeParse(value).data;
}
