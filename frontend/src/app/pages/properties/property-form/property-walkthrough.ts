import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { of, switchMap, throwError, timer } from 'rxjs';
import { FormControl } from '@angular/forms';
import {
  PropertyListItem,
  propertyListItemDisplayNameMax,
  propertyListItemAddressMax,
} from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { RecordSearch } from '../../../templates/record-select/record-select';

export interface NewProperty {
  name: string;
  shortName: string;
  address: string;
  landlordId: string;
  contactId?: string;
  facilityNote: string;
  note: string;
}

export const limits = {
  name: propertyListItemDisplayNameMax,
  address: propertyListItemAddressMax,
  shortName: 10,
  note: 2000,
};

// Until creation has a schema, the list has matching limits for all three required fields.
type RequiredFields = Pick<typeof PropertyListItem.shape, 'displayName' | 'address' | 'landlordId'>;
export function walkthroughChecks(
  controls: {
    name: FormControl<string>;
    address: FormControl<string>;
    landlordId: FormControl<string | null>;
  },
  labels: Record<'name' | 'address' | 'landlordId', string>,
  focus: (field: keyof NewProperty) => void,
) {
  const checks = contractChecks<RequiredFields>(
    PropertyListItem,
    { displayName: controls.name, address: controls.address, landlordId: controls.landlordId },
    { displayName: labels.name, address: labels.address, landlordId: labels.landlordId },
    (field) => focus(field === 'displayName' ? 'name' : field),
  );
  return {
    save: checks.save,
    blur(field: keyof NewProperty) {
      if (field === 'name') checks.blur('displayName');
      if (field === 'address' || field === 'landlordId') checks.blur(field);
    },
  };
}

const parties = [
  { name: '林怡君', category: '個人', phones: ['0912-345-678', '02-2345-6789'] },
  { name: '林怡君', category: '個人', phones: ['0933-456-789'] },
  { name: '許文清', category: '個人', phones: [] },
  {
    name: '臺灣北區住宅及商業不動產開發經營管理顧問股份有限公司臺北市中正區和平東路都市更新與資產服務第一分公司',
    category: '公司',
    phones: ['02-2233-4567'],
  },
].map(({ name, category, phones }, index) => ({
  id: `0193f0a0-0000-7000-8000-00000000000${index}`,
  primary: name,
  secondary: `${category}，${phones[0] ?? '沒有電話'}${phones.length > 1 ? `（共 ${phones.length} 筆）` : ''}`,
}));

function failure(status: number, title: string, fields: Record<string, string> = {}) {
  const code = 'walkthrough';
  const errors = Object.entries(fields).map(([field, message]) => ({ field, message, code }));
  return throwError(
    () =>
      new HttpErrorResponse({
        status,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
        error: {
          type: 'about:blank',
          status,
          title,
          code,
          errors,
          ...(errors.length && { operationRefused: true }),
        },
      }),
  );
}

@Injectable()
export class PropertyWalkthrough {
  readonly search: RecordSearch = (query, limit) => {
    const matches = parties.filter(
      (item) => item.primary.includes(query) || item.secondary.includes(query),
    );
    return of({ items: matches.slice(0, limit), hasMore: matches.length > limit });
  };

  private pendingKey?: string;

  create(body: NewProperty, key: string) {
    const retry = key === this.pendingKey;
    this.pendingKey = key;
    return timer(400).pipe(switchMap(() => reply(body, retry)));
  }
}

function reply(body: NewProperty, retry: boolean) {
  if (body.name === '結果未知' && !retry) {
    return failure(503, '伺服器暫時無法回應。');
  }
  if (body.name === '表單錯誤') return failure(403, '您沒有新增物業的權限。');
  const fields: Record<string, string> = {};
  if (body.name === '幸福大樓') fields['name'] = '物業名稱重複，請改用其他名稱。';
  if (body.landlordId === parties[2].id) fields['landlordId'] = '房東沒有電話。';
  if (body.contactId === parties[2].id) fields['contactId'] = '聯絡人沒有電話。';
  return Object.keys(fields).length ? failure(422, '請修正以下欄位。', fields) : of(undefined);
}
