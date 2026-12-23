import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { mergeMap, of, throwError } from 'rxjs';

import type { Facility, FieldError } from '../../api/generated/client/model';

export interface Creation {
  category: Facility['category'] | null;
  name: string;
}
export const refusals = ['walkthrough.invalid'];

function reject(title: string, errors: FieldError[] = []) {
  return throwError(
    () =>
      new HttpErrorResponse({
        status: 422,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
        error: { type: 'about:blank', title, status: 422, code: refusals[0], errors },
      }),
  );
}

function answer({ category, name }: Creation, save: (category: Facility['category']) => void) {
  const errors: FieldError[] = [];
  if (!category) errors.push({ field: 'category', code: 'required', message: '請選擇清單' });
  if (!name) errors.push({ field: 'name', code: 'required', message: '請填寫名稱' });
  if (!category || errors.length) return reject('請確認下列欄位。', errors);
  if (name === '失敗') return reject('無法儲存設施，請稍後再試。');
  save(category);
  return of(undefined);
}

const names = ['冷氣', '床組', '書桌', '椅子', '矮櫃', '衣櫥', '電梯', '門禁設備'];
const unknown = '結果未知';
const failed = '門禁設備';
const failure = '無法變更設施狀態，請稍後再試。';

@Injectable({ providedIn: 'root' })
export class FacilityWalkthrough {
  private items: Facility[] = names.map((name, index) => ({
    id: String(index),
    category: index < 6 ? 'room' : 'public',
    status: index === 3 ? 'inactive' : 'active',
    allowedActions: ['rename', index === 3 ? 'restore' : 'disable'],
    name,
  }));

  list() {
    return of({ items: this.items, total: this.items.length, page: 1, pageSize: 20 });
  }

  create(body: Creation, key: string) {
    if (this.items.some((item) => item.id === key)) return of(undefined);
    return answer(body, (category) => {
      this.items = [
        {
          id: key,
          category,
          name: body.name,
          status: 'active',
          allowedActions: ['rename', 'disable'],
        },
        ...this.items,
      ];
    }).pipe(
      mergeMap(() =>
        body.name === unknown
          ? throwError(() => new HttpErrorResponse({ status: 0 }))
          : of(undefined),
      ),
    );
  }

  rename(item: Facility, name: string) {
    return answer({ ...item, name }, () => this.replace({ ...item, name }));
  }

  changeStatus(item: Facility, disable: boolean) {
    if (item.name === failed) return reject(failure);
    this.replace({
      ...item,
      status: disable ? 'inactive' : 'active',
      allowedActions: ['rename', disable ? 'restore' : 'disable'],
    });
    return of(undefined);
  }

  private replace(item: Facility) {
    this.items = this.items.map((row) => (row.id === item.id ? item : row));
  }
}
