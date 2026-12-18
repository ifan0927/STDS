import { Params } from '@angular/router';

import { ListUsersParams, ListUsersSort, UserStatus } from '../../../api/generated/client/model';
import {
  listUsersQueryPageSizeDefault,
  listUsersQueryPageSizeMax,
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

/** The query parameters as the router hands them over: strings, or absent. */
export interface UserListUrlParams {
  page?: string;
  pageSize?: string;
  sort?: string;
  q?: string;
  status?: string;
}

// The contract's defaults (generated from api/openapi.yaml).
export const userListDefaults: UserListQuery = {
  page: 1,
  pageSize: listUsersQueryPageSizeDefault,
  sort: listUsersQuerySortDefault,
  q: '',
  status: null,
};

/** Reads the URL. A missing or hand-edited bad value falls back to the default. */
export function readUserListQuery(url: UserListUrlParams): UserListQuery {
  return {
    page: wholeNumber(url.page, 1, Number.MAX_SAFE_INTEGER) ?? userListDefaults.page,
    pageSize: wholeNumber(url.pageSize, 1, listUsersQueryPageSizeMax) ?? userListDefaults.pageSize,
    sort: readSort(url.sort),
    // Longer than the contract allows, the backend would refuse the whole list.
    q: atMost(url.q, listUsersQueryQMax) ?? userListDefaults.q,
    status: oneOf(url.status, Object.values(UserStatus)) ?? userListDefaults.status,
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
