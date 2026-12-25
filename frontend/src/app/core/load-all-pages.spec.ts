import { Observable, of, Subject, throwError } from 'rxjs';

import { ListPage, loadAllPages } from './load-all-pages';

function page(number: number, items: string[], total: number, pageSize = 2): ListPage<string> {
  return { items, page: number, pageSize, total };
}

describe('loadAllPages', () => {
  it('asks for one page when the first holds the total', () => {
    const load = vi.fn((n: number) => of(page(n, ['a', 'b'], 2)));
    const result = vi.fn();
    loadAllPages(load).subscribe(result);
    expect(load.mock.calls).toEqual([[1]]);
    expect(result).toHaveBeenCalledExactlyOnceWith(['a', 'b']);
  });

  it('asks for the next pages in turn and keeps the items in order', () => {
    const pages: Record<number, string[]> = { 1: ['a', 'b'], 2: ['c', 'd'], 3: ['e'] };
    const load = vi.fn((n: number) => of(page(n, pages[n], 5)));
    const result = vi.fn();
    loadAllPages(load).subscribe(result);
    expect(load.mock.calls).toEqual([[1], [2], [3]]);
    expect(result).toHaveBeenCalledExactlyOnceWith(['a', 'b', 'c', 'd', 'e']);
  });

  it('gives an empty list for an empty first page', () => {
    const result = vi.fn();
    loadAllPages(() => of(page(1, [], 0))).subscribe(result);
    expect(result).toHaveBeenCalledExactlyOnceWith([]);
  });

  it('waits for each page before asking for the next', () => {
    const answers = [new Subject<ListPage<string>>(), new Subject<ListPage<string>>()];
    const load = vi.fn((n: number) => answers[n - 1]);
    const result = vi.fn();
    loadAllPages(load).subscribe(result);
    expect(load).toHaveBeenCalledTimes(1);
    answers[0].next(page(1, ['a', 'b'], 3));
    answers[0].complete();
    expect(load).toHaveBeenCalledTimes(2);
    expect(result).not.toHaveBeenCalled();
    answers[1].next(page(2, ['c'], 3));
    answers[1].complete();
    expect(result).toHaveBeenCalledExactlyOnceWith(['a', 'b', 'c']);
  });

  it('fails the whole list when a later page fails, without partial items', () => {
    const failure = new Error('page 2');
    const load = (n: number): Observable<ListPage<string>> =>
      n === 1 ? of(page(1, ['a', 'b'], 3)) : throwError(() => failure);
    const result = vi.fn();
    const error = vi.fn();
    loadAllPages(load).subscribe({ next: result, error });
    expect(result).not.toHaveBeenCalled();
    expect(error).toHaveBeenCalledExactlyOnceWith(failure);
  });

  it('cancels the page in flight on unsubscribe', () => {
    const second = new Subject<ListPage<string>>();
    const load = (n: number) => (n === 1 ? of(page(1, ['a', 'b'], 3)) : second);
    const subscription = loadAllPages(load).subscribe();
    expect(second.observed).toBe(true);
    subscription.unsubscribe();
    expect(second.observed).toBe(false);
  });
});
