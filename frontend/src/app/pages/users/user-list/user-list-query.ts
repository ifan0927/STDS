import { Params } from '@angular/router';

import { ListUsersParams, ListUsersSort, UserStatus } from '../../../api/generated/client/model';
import {
  listUsersQueryPageDefault,
  listUsersQueryPageMax,
  listUsersQueryPageMin,
  listUsersQueryPageSizeDefault,
  listUsersQueryPageSizeMax,
  listUsersQueryPageSizeMin,
  listUsersQueryQMax,
  listUsersQuerySortDefault,
} from '../../../api/generated/zod/platform/platform.zod';

/**
 * The state of the people list. It lives in the URL's query parameters
 * (`/users?page=2&pageSize=50&sort=-createdAt&q=amy&status=active`), so a
 * refresh, the back button, or a shared link shows the same list.
 */
export interface UserListQuery {
  page: number;
  pageSize: number;
  sort: ListUsersSort;
  /** Search text; empty for no search. */
  q: string;
  /** null lists every status. */
  status: UserStatus | null;
}

/**
 * A query parameter as the router hands it over: absent, a string, or an
 * array when the name repeats (`?q=a&q=b`).
 */
export type UrlValue = string | string[] | undefined;

/** The list's query parameters, as the router hands them over. */
export interface UserListUrlParams {
  page?: UrlValue;
  pageSize?: UrlValue;
  sort?: UrlValue;
  q?: UrlValue;
  status?: UrlValue;
}

// The contract's defaults (generated from api/openapi.yaml).
export const userListDefaults: UserListQuery = {
  page: listUsersQueryPageDefault,
  pageSize: listUsersQueryPageSizeDefault,
  sort: listUsersQuerySortDefault,
  q: '',
  status: null,
};

/** Reads the URL. A missing or hand-edited bad value falls back to the default. */
export function readUserListQuery(url: UserListUrlParams): UserListQuery {
  return {
    // Outside the contract's range, the backend would refuse the whole list.
    page:
      wholeNumber(single(url.page), listUsersQueryPageMin, listUsersQueryPageMax) ??
      userListDefaults.page,
    pageSize:
      wholeNumber(single(url.pageSize), listUsersQueryPageSizeMin, listUsersQueryPageSizeMax) ??
      userListDefaults.pageSize,
    sort: readSort(single(url.sort)),
    // Longer than the contract allows, the backend would refuse the whole list.
    q: atMost(single(url.q), listUsersQueryQMax) ?? userListDefaults.q,
    status: oneOf(single(url.status), Object.values(UserStatus)) ?? userListDefaults.status,
  };
}

/** A contract `sort` value (`email`, `-createdAt`, ...); anything else gives the default. */
export function readSort(value: string | undefined): ListUsersSort {
  return oneOf(value, Object.values(ListUsersSort)) ?? userListDefaults.sort;
}

/** The query parameters for the URL; defaults are left out to keep links short. */
export function toUrlParams(query: UserListQuery): Params {
  const params: Params = {};
  for (const key of Object.keys(userListDefaults) as (keyof UserListQuery)[]) {
    if (query[key] !== userListDefaults[key]) {
      params[key] = query[key];
    }
  }
  return params;
}

/** The parameters for GET /users. */
export function toRequestParams(query: UserListQuery): ListUsersParams {
  const { page, pageSize, sort, q, status } = query;
  return { page, pageSize, sort, ...(q ? { q } : {}), ...(status ? { status } : {}) };
}

// A repeated parameter is a bad value like any other: which one was meant
// is unknown, and the checks below each take one string (`atMost` would
// measure the array instead).
function single(value: UrlValue): string | undefined {
  return typeof value === 'string' ? value : undefined;
}

function wholeNumber(value: string | undefined, min: number, max: number): number | null {
  const n = Number(value);
  return value !== undefined && Number.isInteger(n) && n >= min && n <= max ? n : null;
}

// Counts UTF-16 units, like the search box's maxlength. The backend counts
// characters, never more than that, so it accepts whatever passes here.
function atMost(value: string | undefined, max: number): string | null {
  return value !== undefined && value.length <= max ? value : null;
}

function oneOf<T extends string>(value: string | undefined, allowed: T[]): T | null {
  return allowed.find((item) => item === value) ?? null;
}
