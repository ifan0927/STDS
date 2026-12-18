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
import { atMost, oneOf, UrlValue, wholeNumber } from '../../../core/list-query';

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
      wholeNumber(url.page, listUsersQueryPageMin, listUsersQueryPageMax) ?? userListDefaults.page,
    pageSize:
      wholeNumber(url.pageSize, listUsersQueryPageSizeMin, listUsersQueryPageSizeMax) ??
      userListDefaults.pageSize,
    sort: readSort(url.sort),
    q: atMost(url.q, listUsersQueryQMax) ?? userListDefaults.q,
    status: oneOf(url.status, Object.values(UserStatus)) ?? userListDefaults.status,
  };
}

/** A contract `sort` value (`email`, `-createdAt`, ...); anything else gives the default. */
export function readSort(value: UrlValue): ListUsersSort {
  return oneOf(value, Object.values(ListUsersSort)) ?? userListDefaults.sort;
}

/** The parameters for GET /users. */
export function toRequestParams(query: UserListQuery): ListUsersParams {
  const { page, pageSize, sort, q, status } = query;
  return { page, pageSize, sort, ...(q ? { q } : {}), ...(status ? { status } : {}) };
}
