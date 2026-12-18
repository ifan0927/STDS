import { HttpErrorResponse, HttpStatusCode } from '@angular/common/http';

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
  /** No data: e.g. the record does not exist. */
  | { kind: 'empty'; title: string; description?: string }
  /** The person may not see this. */
  | { kind: 'forbidden' }
  /** Loading failed; `message` is the backend's, or a generic one. */
  | { kind: 'error'; message: string };

/** A load, as an rxResource exposes it; see viewStateFor. */
export interface Load {
  /**
   * What to show when the address names no record the contract accepts
   * (checkedPathParam `invalid`); undefined otherwise. Such a value is
   * never sent, so this is decided before anything about the load.
   */
  invalidAddress?: { title: string; description?: string };
  /** Whether a request is in flight: the resource's isLoading(). */
  loading: boolean;
  /** Why loading failed: the resource's error(); undefined when it did not. */
  error: unknown;
}

/**
 * What a page shows for its load: the invalid address, else 載入中 while
 * loading, else the failure (see errorState), else its content. A page
 * with several loads passes them as one: loading while any loads, and the
 * first error.
 */
export function viewStateFor(load: Load): ViewState {
  if (load.invalidAddress) {
    return { kind: 'empty', ...load.invalidAddress };
  }
  if (load.loading) {
    return { kind: 'loading' };
  }
  if (load.error !== undefined) {
    return errorState(load.error);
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
    ? { kind: 'empty', title: message }
    : { kind: 'error', message };
}
