import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { NEVER, of, throwError } from 'rxjs';
import type { Party, PartyList, FieldError } from '../../api/generated/client/model';

export type Details = Pick<Party, 'name' | 'category' | 'phones'>;

const allowedActions = ['leasing.party.update', 'leasing.party.delete'];
const sample: Details = {
  name: '王小明',
  category: 'person',
  phones: ['0912-345-678', '02-2345-6789'],
};

function failure(status: number, title: string, errors?: FieldError[]) {
  return throwError(
    () =>
      new HttpErrorResponse({
        status,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
        error: { type: 'about:blank', status, title, code: 'walkthrough', errors },
      }),
  );
}

const loadError = '無法載入客戶，請稍後再試。';
const notFound = '找不到此客戶';
const formTrigger = '表單錯誤';
const conflict = '客戶資料已變更，請重新載入。';
const unknownTrigger = '結果未知';
const unavailable = '伺服器暫時無法回應。';
const fieldTrigger = '欄位錯誤';
const nameError = '請確認客戶名稱。';
const phoneError = '請確認電話號碼。';
const invalid = '請修正以下欄位。';
const deleteError = '無法刪除此客戶，請稍後再試。';

@Injectable({ providedIn: 'root' })
export class PartyWalkthrough {
  private readonly records = new Map<string, Party>();
  private readonly changes = new Map<string, Party | null>();

  list(page: PartyList, q: string, category: Party['category'] | null) {
    for (const row of page.items) this.records.set(row.id, row);
    if (!this.changes.size) return page;
    const saved = [...this.changes.values()].filter(
      (row): row is Party =>
        !!row &&
        (!category || row.category === category) &&
        [row.name, ...row.phones].some((value) => value.includes(q)),
    );
    const items = [...saved, ...page.items.filter((row) => !this.changes.has(row.id))];
    return { ...page, items, total: page.total + items.length - page.items.length };
  }

  get(id: string) {
    if (id === 'loading') return NEVER;
    if (id === 'error') return failure(500, loadError);
    const row = this.changes.has(id) ? this.changes.get(id) : this.records.get(id);
    if (row) return of(row);
    if (!this.changes.has(id) && ['sample', 'readonly', 'empty', 'blocked'].includes(id)) {
      return of({
        ...sample,
        id,
        phones: id === 'empty' ? [] : sample.phones,
        allowedActions: id === 'readonly' ? [] : allowedActions,
      });
    }
    return failure(404, notFound);
  }

  save(body: Details, id: string, key?: string) {
    if (body.name === formTrigger) return failure(409, conflict);
    if (key && body.name === unknownTrigger && !this.changes.has(key)) {
      this.changes.set(key, { ...body, id: key, allowedActions });
      return failure(503, unavailable);
    }
    const errors: FieldError[] = [];
    if (body.name === fieldTrigger)
      errors.push({ field: 'name', code: 'name', message: nameError });
    if (body.phones[1] === '000')
      errors.push({ field: 'phones[1]', code: 'phone', message: phoneError });
    if (errors.length) return failure(422, invalid, errors);
    this.changes.set(id, {
      ...body,
      id,
      allowedActions: this.records.get(id)?.allowedActions ?? allowedActions,
    });
    return of(undefined);
  }

  delete(id: string) {
    if (id === 'blocked') return failure(409, deleteError);
    this.changes.set(id, null);
    return of(undefined);
  }
}
