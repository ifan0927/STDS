import { inject, Signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { map } from 'rxjs';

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
