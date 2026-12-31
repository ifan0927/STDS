import { inject, signal, type Signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, NavigationStart, Router } from '@angular/router';
import { SelectableList } from '../../../templates/selectable-list/selectable-list';

// Keep tenant names and phone numbers out of URLs and browser storage.
// Back can restore a search only during this visit to the workbench.
export function workbenchSearch(list: Signal<SelectableList | undefined>, cancel: () => void) {
  const router = inject(Router);
  const history = new Map<number, string>();
  const search = signal('');
  function restore(value: string) {
    search.set(value);
    list()?.setSearch(value);
  }
  let back: { id: number; search: string } | undefined;
  router.events.pipe(takeUntilDestroyed()).subscribe((event) => {
    if (event instanceof NavigationStart && event.navigationTrigger === 'popstate') {
      back = { id: event.id, search: history.get(event.restoredState?.navigationId ?? -1) ?? '' };
    }
    if (event instanceof NavigationEnd && event.id === back?.id) {
      cancel();
      restore(back.search);
      back = undefined;
    }
  });
  function remember() {
    const id = router.lastSuccessfulNavigation()?.id;
    if (id !== undefined) history.set(id, search());
  }
  function selectTab(tab: string | null) {
    remember();
    void router.navigate([], { queryParamsHandling: 'merge', queryParams: { tab } });
  }

  function selectLease(lease: string): void {
    remember();
    void router.navigate([], {
      queryParamsHandling: 'merge',
      queryParams: { lease, tab: null },
    });
  }

  return { search, restore, remember, selectTab, selectLease };
}
