import { EMPTY, expand, Observable, reduce } from 'rxjs';

/** One page of a paged list, as every list endpoint answers (ADR 0020). */
export interface ListPage<T> {
  items: T[];
  page: number;
  pageSize: number;
  total: number;
}

/**
 * Every item of a paged list, for screens that need the whole list at once
 * (a dropdown, a selectable list). `load` asks for one page; ask with the
 * contract's largest page size so few requests are needed. Pages are asked
 * for one after another, from page 1 until `page * pageSize` reaches the
 * total of the last answer, and the items come out once, in order. A failed
 * page fails the whole list; unsubscribing cancels the page in flight.
 */
export function loadAllPages<T>(load: (page: number) => Observable<ListPage<T>>): Observable<T[]> {
  return load(1).pipe(
    expand(({ page, pageSize, total }) => (page * pageSize < total ? load(page + 1) : EMPTY)),
    reduce((all: T[], { items }) => all.concat(items), []),
  );
}
