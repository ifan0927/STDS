import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';
import { Resource } from '@angular/core';

import { readProblem } from './problem';

/**
 * What a page (later: a section) shows instead of, or as, its content.
 * Every template takes one; templates/view-state shows each kind the same
 * way on every screen.
 */
export type ViewState =
  /** The content itself. */
  | { kind: 'ready' }
  | { kind: 'loading' }
  /** What the page shows does not exist: a deleted record, a wrong address. */
  | { kind: 'notFound'; title: string; description?: string }
  /**
   * It exists, and has nothing in it yet: e.g. a lease with no payments.
   * `title` says what is missing (尚無繳款紀錄); not an error.
   */
  | { kind: 'empty'; title: string; description?: string }
  /** The person may not see this. */
  | { kind: 'forbidden' }
  /** Loading failed; `message` is the backend's, or a generic one. */
  | { kind: 'error'; message: string };

/** What viewStateFor reads of a resource (rxResource, httpResource). */
export type LoadingResource = Pick<Resource<unknown>, 'status' | 'error'>;

/** A page's loads; see viewStateFor. */
export interface Load {
  /**
   * What to show when the address names no record the contract accepts
   * (checkedPathParam `invalid`); undefined otherwise. Such a value is
   * never sent, so this is decided before anything about the load.
   */
  invalidAddress?: { title: string; description?: string };
  /** The resources the page needs before it can show its content. */
  resources: readonly LoadingResource[];
}

/**
 * What a page shows for its loads: the invalid address, else 載入中 while
 * any resource loads for the first time or for a new request, else the
 * first failure (see errorState), else its content.
 *
 * A reload of the same request (`status()` is `reloading`, e.g. after
 * `reload()`) keeps what is shown: the content stays, with what the person
 * typed, the backend's field errors and the scroll position, and the new
 * value replaces the old one when it arrives. Only `loading` (the first
 * request, or a different one such as another id) replaces the content.
 */
export function viewStateFor(load: Load): ViewState {
  if (load.invalidAddress) {
    return { kind: 'notFound', ...load.invalidAddress };
  }
  if (load.resources.some((resource) => resource.status() === 'loading')) {
    return { kind: 'loading' };
  }
  const error = load.resources.map((resource) => resource.error()).find((e) => e !== undefined);
  if (error !== undefined) {
    return errorState(error);
  }
  return { kind: 'ready' };
}

/**
 * What a page shows when loading failed:
 *
 * - 403: the person may not see it.
 * - 404: the record does not exist; the backend's message says which kind.
 * - anything else: the backend's message, or a generic one.
 */
export function errorState(error: unknown): ViewState {
  const status = error instanceof HttpErrorResponse ? error.status : null;
  if (status === HttpStatusCode.Forbidden) {
    return { kind: 'forbidden' };
  }
  const { message } = readProblem(error);
  return status === HttpStatusCode.NotFound
    ? { kind: 'notFound', title: message }
    : { kind: 'error', message };
}
