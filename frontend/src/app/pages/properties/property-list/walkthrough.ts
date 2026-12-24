import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { of, throwError } from 'rxjs';
import type { PropertyListItem, PropertyStatus } from '../../../api/generated/client/model';

export const end = 'leasing.property.end';
export const resume = 'leasing.property.resume';
export const remove = 'leasing.property.delete';
export type Operation = typeof end | typeof resume | typeof remove;
export type Row = PropertyListItem & { blockedActions?: { action: string; reason: string }[] };

const samples = [
  ['山景大樓', '新北市板橋區山景街 12 號', '山林開發'],
  ['光明透天', '臺中市西區光明路 53 號', '李小華'],
  ['幸福大樓', '臺北市中正區中庭路三段 126 巷 18 號 3 樓', '王小明'],
  ['和平公寓', '新北市板橋區和平街 2 號', '大明公司'],
  ...Array.from({ length: 18 }, (_, i) => [
    `春風社區第 ${String(i + 1).padStart(2, '0')} 棟`,
    `臺中市西區春風路 ${i + 1} 號`,
    '晴空資產',
  ]),
];
const blocked = { action: remove, reason: '此物業仍有房間，無法刪除。' };
const failure = '無法結束代管，請稍後再試。';

// Temporary in-memory responses for the opt-in walkthrough. Keep changes across navigation.
@Injectable({ providedIn: 'root' })
export class Walkthrough {
  private items = samples.map(([displayName, address, landlordName], index) => ({
    id: String(index),
    landlordId: String(index),
    displayName,
    address,
    landlordName,
    status: (index === 3 ? 'ended' : 'managed') as PropertyStatus,
  }));

  list(
    page: number,
    pageSize: number,
    status: PropertyStatus | null,
    sort: string,
    admin: boolean,
  ) {
    const matches = this.items.filter((item) => !status || item.status === status);
    if (sort === '-name') matches.reverse();
    const items = matches.slice((page - 1) * pageSize, page * pageSize).map((item): Row => {
      const allowedActions = ['leasing.property.update', item.status === 'managed' ? end : resume];
      if (admin && item.id === '1') return { ...item, allowedActions, blockedActions: [blocked] };
      if (admin) allowedActions.push(remove);
      return { ...item, allowedActions };
    });
    return of({ items, page, pageSize, total: matches.length });
  }

  run(id: string, operation: Operation) {
    if (id === '0' && operation === end) {
      return throwError(
        () =>
          new HttpErrorResponse({
            status: 409,
            headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
            error: { type: 'about:blank', title: failure, status: 409, code: 'conflict' },
          }),
      );
    }
    if (operation === remove) {
      this.items = this.items.filter((item) => item.id !== id);
    } else {
      const item = this.items.find((item) => item.id === id);
      if (item) item.status = operation === end ? 'ended' : 'managed';
    }
    return of(null);
  }
}
