// Walkthrough only. The database has no rooms yet and GET /rooms/{id} is not in
// the contract. Once it is: delete this file and its line in app.config.ts,
// and use the generated client and types instead of RoomWalkthrough and the
// types below.
import {
  HttpErrorResponse,
  HttpEvent,
  HttpHandler,
  HttpHandlerFn,
  HttpHeaders,
  HttpInterceptorFn,
  HttpParams,
  HttpRequest,
  HttpResponse,
} from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { catchError, filter, map, Observable, of, switchMap, throwError } from 'rxjs';

import type {
  PropertyFacility,
  PropertyList,
  PropertyListItem,
  RoomList,
  RoomListItem,
  RoomType,
} from '../../../api/generated/client/model';
import { loadAllPages } from '../../../core/load-all-pages';

export type RentCycle = 'annual' | 'semiannual' | 'quarterly' | 'monthly';

/** One way to pay, as GET /rooms/{id} will answer it (field names from its issue). */
export interface RoomRent {
  cycle: RentCycle;
  /** Whole NT dollars. */
  monthlyRent: number;
  /** Months billed per period, in half months (23 is 11.5 months). */
  billingHalfMonths: number;
  /** Whole NT dollars per period, worked out by the backend. */
  amountDue: number;
}

/** A room as GET /rooms/{id} will answer it: the list fields and these. */
export interface RoomDetail extends RoomListItem {
  /** In the order annual, semiannual, quarterly, monthly; empty when none. */
  rents: RoomRent[];
  /** As the property's facilities: by name, inactive ones included. */
  facilities: PropertyFacility[];
  /** Empty when not filled in. */
  note: string;
}

/** Stands in for the generated client's GET /rooms/{id}. */
@Injectable({ providedIn: 'root' })
export class RoomWalkthrough {
  private readonly http = inject(HttpHandler);

  getRoom(id: string): Observable<RoomDetail> {
    return this.http.handle(new HttpRequest('GET', `/api/v1/rooms/${id}`)).pipe(
      filter((event) => event instanceof HttpResponse),
      map(({ body }) => body as RoomDetail),
    );
  }
}

const rent = (cycle: RentCycle, monthlyRent: number, halves: number, amountDue: number) => ({
  ...{ cycle, monthlyRent, billingHalfMonths: halves, amountDue },
});
// Amounts as the backend works them out (LEASE-021); the screen only shows them.
const fourWays = [
  rent('annual', 8000, 23, 92000),
  rent('semiannual', 8200, 12, 49200),
  rent('quarterly', 8300, 6, 24900),
  rent('monthly', 8500, 2, 8500),
];
const monthlyOnly = [rent('monthly', 12800, 2, 12800)];
const halfYearOrMonth = [rent('semiannual', 6850, 11, 37675), rent('monthly', 7200, 2, 7200)];
// Five-digit monthly rents, the widest amounts a cell shows.
const fiveDigits = [
  rent('annual', 38500, 23, 442750),
  rent('semiannual', 39200, 12, 235200),
  rent('quarterly', 39500, 6, 118500),
  rent('monthly', 39800, 2, 39800),
];
const parkingRents = [rent('quarterly', 2750, 6, 16500), rent('monthly', 3000, 2, 3000)];

const facility = (n: number, name: string, status: 'active' | 'inactive' = 'active') => ({
  ...{ id: `0193f0c0-0000-7000-8000-${String(n).padStart(12, '0')}`, name, status },
});
const [aircon, fridge, washer, desk, heater] = ['冷氣', '冰箱', '洗衣機', '書桌', '熱水器'].map(
  (name, i) => facility(i + 1, name),
);
const cable = facility(6, '第四台', 'inactive');
const suite = [aircon, fridge, washer, desk];

const clauses = [
  '入住前請和房東一起抄水電表度數並拍照，退租時以此為準。',
  '垃圾依清潔隊時間分類，資源回收放在一樓後門的藍色桶子。',
  '冷氣每半年清洗濾網一次，費用由房東負擔，請配合開門。',
  '晚上十點後請降低音量，走廊與樓梯不得堆放私人物品。',
  '房客自行加裝的設備，退租時須恢復原狀或事先和房東談好。',
];
// 2,000 characters on many lines, the longest note allowed.
const longNote = Array.from(
  Array.from({ length: 70 }, (_, i) => `第 ${i + 1} 條：${clauses[i % clauses.length]}`).join('\n'),
)
  .slice(0, 2000)
  .join('');

interface Extra {
  rents: RoomRent[];
  facilities: PropertyFacility[];
  note: string;
}
type Sample = [number: string, type: RoomType, floor: string, area?: number, extra?: Extra];
const none: Extra = { rents: [], facilities: [], note: '' };
const inactive = { ...none, facilities: [aircon] };

// Fifty rooms on five floors, already in room number order; two disabled.
const fifty: Sample[] = Array.from({ length: 50 }, (_, i) => {
  const floor = Math.floor(i / 10) + 1;
  const number = `${floor}${String((i % 10) + 1).padStart(2, '0')}`;
  const type: RoomType = i >= 48 ? 'apartment' : i % 7 === 3 ? 'shared' : 'suite';
  const rents = type === 'apartment' ? fiveDigits : [fourWays, monthlyOnly, halfYearOrMonth][i % 3];
  const facilities = type === 'shared' ? [aircon, desk] : suite;
  const note = i % 5 === 0 ? '靠電梯，窗戶朝東。' : '';
  const extra = i === 13 || i === 26 ? inactive : { rents, facilities, note };
  return [number, type, `${floor} 樓`, 612 + ((i * 137) % 900), extra];
});

const byLift = { rents: fourWays, facilities: suite, note: '靠電梯，窗戶朝東。' };
const twoLines = {
  rents: halfYearOrMonth,
  facilities: [aircon, fridge, heater, washer, cable],
  note: '房東住一樓，假日施工請先告知。\n陽台不得加裝鐵窗。',
};
const longest = { rents: fourWays, facilities: suite, note: longNote };

// Every type, a 20-character number, a parking space with neither floor,
// area nor facilities, a disabled room, in the order of LEASE-023.
const mixed: Sample[] = [
  ['2F-2', 'suite', '2 樓', 825, byLift],
  ['2F-10', 'shared', '2 樓', 450, inactive],
  ['99', 'apartment', '9 樓', 2860, twoLines],
  ['101', 'house', '1 樓', 4512, { rents: fiveDigits, facilities: [aircon, heater], note: '' }],
  ['A2', 'suite', '3 樓', 700, { rents: monthlyOnly, facilities: [aircon, desk], note: '' }],
  ['A10', 'suite', '3 樓', 1050, { rents: fourWays, facilities: [desk, cable], note: '' }],
  ['B1景觀露台套房含獨立儲藏室及洗衣工作間', 'suite', '頂樓加蓋', 1838, longest],
  ['車位2', 'parking', '', undefined, { ...none, rents: parkingRents }],
  ['車位10', 'parking', 'B1', 375, { ...none, rents: monthlyOnly }],
];

/** The first property has 50 rooms, the second none, every other one the mixed set. */
function roomsOf(property: PropertyListItem, position: number): FixedRoom[] {
  const samples = position === 0 ? fifty : position === 1 ? [] : mixed;
  return samples.map(([number, type, floor, area, extra = none], index) => ({
    item: {
      id: `0193f0b0-0000-7000-8000-${String(position).padStart(4, '0')}${String(index).padStart(8, '0')}`,
      ...{
        propertyId: property.id,
        propertyDisplayName: property.displayName,
        number,
        type,
        floor,
      },
      ...(area === undefined ? {} : { areaHundredths: area }),
      status: extra === inactive ? 'inactive' : 'rentable',
      ...{ allowedActions: [], blockedActions: [] },
    },
    extra,
  }));
}

interface FixedRoom {
  item: RoomListItem;
  extra: Extra;
}

function fixedRooms(next: HttpHandlerFn): Observable<FixedRoom[]> {
  const page = (n: number) =>
    next(
      new HttpRequest('GET', '/api/v1/properties', {
        params: new HttpParams({ fromObject: { page: n, pageSize: 100 } }),
      }),
    ).pipe(
      filter((event) => event instanceof HttpResponse),
      map(({ body }) => body as PropertyList),
    );
  return loadAllPages(page).pipe(map((properties) => properties.flatMap(roomsOf)));
}

function listReply(rooms: FixedRoom[], params: HttpParams): HttpResponse<RoomList> {
  const [propertyId, q] = [params.get('propertyId'), (params.get('q') ?? '').toLowerCase()];
  const [page, pageSize] = [Number(params.get('page')), Number(params.get('pageSize'))];
  const all = rooms
    .map(({ item }) => item)
    .filter((room) => propertyId === null || room.propertyId === propertyId)
    .filter(({ number }) => number.toLowerCase().includes(q));
  const items = all.slice((page - 1) * pageSize, page * pageSize);
  return new HttpResponse({ status: 200, body: { items, page, pageSize, total: all.length } });
}

function detailReply(rooms: FixedRoom[], id: string): Observable<HttpEvent<unknown>> {
  const room = rooms.find(({ item }) => item.id === id.toLowerCase());
  if (room) return of(new HttpResponse({ status: 200, body: { ...room.item, ...room.extra } }));
  const error = { type: 'about:blank', title: '找不到此房間', status: 404 };
  const headers = new HttpHeaders({ 'Content-Type': 'application/problem+json' });
  return throwError(
    () =>
      new HttpErrorResponse({
        ...{ status: 404, headers, url: `/api/v1/rooms/${id}` },
        error: { ...error, code: 'leasing.room_not_found' },
      }),
  );
}

/**
 * Answers the rooms list with the fixed rooms while the backend has none, and
 * GET /rooms/{id} while the backend has no such path. A backend that answers
 * (or a screenshot's fixed answer) is passed on as it is.
 */
export const roomsWalkthrough: HttpInterceptorFn = (request, next) => {
  const detail = /^\/api\/v1\/rooms\/([^/]+)$/.exec(request.url);
  if (request.method !== 'GET' || (!detail && request.url !== '/api/v1/rooms')) {
    return next(request);
  }
  if (detail) {
    return next(request).pipe(
      catchError((error: unknown) =>
        error instanceof HttpErrorResponse && error.error?.code === 'platform.route_not_found'
          ? fixedRooms(next).pipe(switchMap((rooms) => detailReply(rooms, detail[1])))
          : throwError(() => error),
      ),
    );
  }
  return next(request).pipe(
    switchMap((event) =>
      event instanceof HttpResponse && (event.body as RoomList).total === 0
        ? fixedRooms(next).pipe(map((rooms) => listReply(rooms, request.params)))
        : of(event),
    ),
  );
};
