// Walkthrough only. Replace with the generated GET /parties client after review.
import { Injectable } from '@angular/core';
import { of } from 'rxjs';

export type PartyCategory = 'person' | 'company';

export interface PartyQuery {
  page: number;
  pageSize: number;
  q: string;
  category: PartyCategory | null;
  sort: 'name' | '-name';
}

interface Party {
  id: string;
  name: string;
  category: PartyCategory;
  phones: string[];
  allowedActions: string[];
}

const names = [
  '江明哲',
  '何佳玲',
  '吳玉芳',
  '李大同',
  '周淑芬',
  '林子涵',
  '林美惠',
  '邱雅雯',
  '徐嘉明',
  '張家豪',
  '許文傑',
  '郭怡安',
  '陳志遠',
  '陳品妤',
  '黃俊宏',
  '楊惠婷',
  '葉佳蓉',
  '劉欣怡',
  '蔡宗翰',
  '鄭秀蘭',
  '謝佩珊',
];

const edit = ['leasing.party.update'];
const parties: Party[] = [
  {
    id: 'a',
    name: '王小明',
    category: 'person',
    phones: ['0912-345-678', '02-2345-6789'],
    allowedActions: edit,
  },
  { id: 'b', name: '王小明', category: 'person', phones: ['0933-111-222'], allowedActions: [] },
  { id: 'c', name: '李小華', category: 'person', phones: [], allowedActions: edit },
  {
    id: 'd',
    name: '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司',
    category: 'company',
    phones: ['02-2765-1101', '02-2765-1102', '02-2765-1103', '02-2765-1104', '02-2765-1105'],
    allowedActions: edit,
  },
  {
    id: 'e',
    name: '大明有限公司',
    category: 'company',
    phones: ['04-2233-4567'],
    allowedActions: edit,
  },
  ...names.map((name, index): Party => ({
    id: String(index),
    name,
    category: 'person',
    phones: [`0928-630-${401 + index}`],
    allowedActions: edit,
  })),
];

@Injectable({ providedIn: 'root' })
export class PartyWalkthrough {
  listParties({ page, pageSize, category, q, sort }: PartyQuery) {
    const digits = q.replaceAll('-', '');
    const matches = parties.filter((party) => {
      if (category && party.category !== category) return false;
      return (
        party.name.includes(q) ||
        (digits !== '' && party.phones.some((phone) => phone.replaceAll('-', '').includes(digits)))
      );
    });
    const direction = sort === 'name' ? 1 : -1;
    matches.sort((a, b) => direction * a.name.localeCompare(b.name, 'zh-TW'));
    const start = (page - 1) * pageSize;
    return of({
      items: matches.slice(start, start + pageSize),
      total: matches.length,
      page,
      pageSize,
    });
  }
}
