// Walkthrough only. Remove this file when the generated client is available.
import { HttpErrorResponse } from '@angular/common/http';
import { NEVER, of, throwError } from 'rxjs';

import { UrlValue } from '../../../core/list-query';

export type Category = 'room' | 'public';
export type Status = 'active' | 'inactive';

export interface FacilityQuery {
  page: number;
  pageSize: number;
  q: string;
  category: Category | null;
  status: Status | null;
}

interface Facility {
  name: string;
  category: Category;
  status: Status;
}

function active(category: Category, names: string[]): Facility[] {
  return names.map((name) => ({ name, category, status: 'active' }));
}

const facilities = [
  ...active('room', ['床組', '衣櫥', '書桌', '椅子', '矮櫃', '電視', '冷氣']),
  ...active('public', [
    '網路設備',
    '門禁設備',
    '監視設備',
    '有線電視',
    '消防設備',
    '自來水',
    '電力照明',
    '開飲機',
    '洗衣機',
    '冷氣機',
    '傢俱設備',
    '鐵捲門',
    '鋁門窗',
    '電梯',
    '其他',
  ]),
];

function listFacilities(
  query: FacilityQuery,
  walkthrough: UrlValue,
  data: readonly Facility[] = facilities,
) {
  if (walkthrough === 'loading') {
    return NEVER;
  }
  if (walkthrough === 'error' || walkthrough === 'forbidden') {
    const status = walkthrough === 'forbidden' ? 403 : 500;
    return throwError(() => new HttpErrorResponse({ status }));
  }

  const { category, status, q, page, pageSize } = query;
  const matches = data.filter(
    (item) =>
      (!category || item.category === category) &&
      (!status || item.status === status) &&
      item.name.includes(q),
  );
  const start = (page - 1) * pageSize;
  return of({ items: matches.slice(start, start + pageSize), total: matches.length });
}

export const facilityWalkthrough = { listFacilities };
