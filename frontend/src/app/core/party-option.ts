import { map } from 'rxjs';
import { LeasingService } from '../api/generated/client';
import type { PropertyParty } from '../api/generated/client/model';
import type { RecordSearch } from '../templates/record-select/record-select';

export function partyOption({ id, name, category, phones }: PropertyParty) {
  const type = category === 'person' ? '個人' : '公司';
  const count = phones.length > 1 ? `（共 ${phones.length} 筆）` : '';
  return { id, primary: name, secondary: `${type}，${phones[0] ?? '沒有電話'}${count}` };
}

export function partySearch(api: LeasingService): RecordSearch {
  return (q, pageSize) =>
    api.listParties({ page: 1, pageSize, ...(q ? { q } : {}) }).pipe(
      map(({ items, total }) => ({
        items: items.map(partyOption),
        hasMore: total > items.length,
      })),
    );
}
