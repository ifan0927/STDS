import { computed, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { LeasingService } from '../../../api/generated/client';
import { listPropertiesQueryPageSizeMax } from '../../../api/generated/zod/leasing/leasing.zod';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { propertyOption } from './workbench-items';

const allProperties = { value: '', label: '全部物業' };

// UUIDs ignore case (the contract accepts both); only the list's own ID is used.
function listedId(value: UrlValue, ids: string[]): string | null {
  const text = typeof value === 'string' ? value.toLowerCase() : undefined;
  return ids.find((id) => id.toLowerCase() === text) ?? null;
}

export function workbenchScope(property: () => UrlValue, forbidden: boolean) {
  const api = inject(LeasingService);
  const properties = rxResource({
    params: () => (forbidden ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        api.listProperties({ page, pageSize: listPropertiesQueryPageSizeMax }),
      ),
  });
  const options = computed(() => [
    allProperties,
    ...(properties.hasValue() ? properties.value().map(propertyOption) : []),
  ]);
  const propertyId = computed(() =>
    listedId(property(), properties.hasValue() ? properties.value().map(({ id }) => id) : []),
  );
  const allShown = computed(() => property() === undefined);
  // '' for every property, an ID for one, undefined when there is nothing to list.
  const scope = computed(() => {
    if (forbidden) return undefined;
    return allShown() ? '' : (propertyId() ?? undefined);
  });

  return { forbidden, properties, options, propertyId, allShown, scope };
}
