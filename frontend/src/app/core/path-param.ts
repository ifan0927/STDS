import { computed, inject, Signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { map } from 'rxjs';
import type { ZodType } from 'zod';

/**
 * A path parameter of the page's route (`:id` in `users/:id/edit`), or
 * undefined when the route has none (`users/new`). Follows navigation
 * between records that reuse the page (/users/a/edit to /users/b/edit).
 *
 * The rule: a value counts only when the route's own path declares
 * `:name`, and it is the URL segment at that position. Nothing else in the
 * address can supply it:
 *
 * - not a query parameter: the router's input binding
 *   (withComponentInputBinding, app.config.ts) fills an input from a query
 *   parameter of the same name, so with an `id` input /users/new?id=x would
 *   load person x and save over them;
 * - not a matrix parameter: the router's paramMap also holds those
 *   (`;id=x`), so with paramMap /users/new;id=x would do the same.
 *
 * Query parameters (list filters, /login?error=) stay inputs; an input
 * bound that way must not share its name with a path parameter of its
 * route, which would win over it.
 *
 * The value is the decoded segment, so it may hold anything, a `/`
 * included (/users/a%2F..%2Fb/edit gives `a/../b`). A page that puts it
 * into an API request must use checkedPathParam instead.
 *
 * Call it in a field initializer: `private readonly id = pathParam('id');`
 */
export function pathParam(name: string): Signal<string | undefined> {
  const route = inject(ActivatedRoute);
  // The segment that holds it: 'users/:id/edit' gives 1; -1 when the path
  // has no `:name`. A page's route keeps its path while the page is shown.
  const position = (route.routeConfig?.path ?? '').split('/').indexOf(`:${name}`);
  // url holds the segments this route matched, each with its matrix
  // parameters apart; it replays the current ones on subscribe, so the
  // signal has a value from the start.
  return toSignal(
    route.url.pipe(map((segments) => (position < 0 ? undefined : segments[position]?.path))),
    { requireSync: true },
  );
}

/** A path parameter checked against the contract; see checkedPathParam. */
export type CheckedPathParam<T> =
  /** The route has no `:name` (e.g. /users/new). */
  | { status: 'absent' }
  /** The address holds a value the contract does not accept. */
  | { status: 'invalid' }
  /** The value, as the contract's schema parsed it. */
  | { status: 'valid'; value: T };

/**
 * pathParam checked against the contract's format for it: pass the
 * generated zod schema of the API path parameter the value goes into
 * (`GetUserParams.shape.id` from api/generated/zod).
 *
 * The rule: a page puts a path parameter into an API request only when it
 * is `valid`. The generated client inserts the value into the request's
 * path as it is, so a value from the address that the contract does not
 * accept can change which resource is asked for: /users/x%2F..%2F<id>/edit
 * gives `x/../<id>`, and GET /api/v1/users/x/../<id> is normalized to
 * another person. An `invalid` value is never sent; the page shows that
 * the record was not found instead.
 *
 * `absent` and `invalid` stay apart: a page that serves both a new record
 * (no `:id` in its route) and an existing one must not treat a bad id as
 * "new".
 *
 * Call it in a field initializer:
 * `private readonly id = checkedPathParam('id', GetUserParams.shape.id);`
 */
export function checkedPathParam<T>(
  name: string,
  schema: ZodType<T>,
): Signal<CheckedPathParam<T>> {
  const raw = pathParam(name);
  return computed(() => {
    const value = raw();
    if (value === undefined) {
      return { status: 'absent' };
    }
    const parsed = schema.safeParse(value);
    return parsed.success ? { status: 'valid', value: parsed.data } : { status: 'invalid' };
  });
}
