import { inject, Signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { map } from 'rxjs';

/**
 * A path parameter of the page's route (`:id` in `users/:id/edit`), or
 * undefined when the route has none (`users/new`). Follows navigation
 * between records that reuse the page (/users/a/edit to /users/b/edit).
 *
 * Pages read path parameters here, not as router-bound inputs: the
 * router's input binding (withComponentInputBinding, app.config.ts) fills
 * an input from a query parameter of the same name as well, so with an
 * `id` input /users/new?id=x would load person x and save over them.
 * Query parameters (list filters, /login?error=) stay inputs; an input
 * bound that way must not share its name with a path parameter of its
 * route, which would win over it.
 *
 * Call it in a field initializer: `private readonly id = pathParam('id');`
 */
export function pathParam(name: string): Signal<string | undefined> {
  const route = inject(ActivatedRoute);
  // paramMap replays the current parameters on subscribe, so the signal
  // has a value from the start.
  return toSignal(route.paramMap.pipe(map((params) => params.get(name) ?? undefined)), {
    requireSync: true,
  });
}
