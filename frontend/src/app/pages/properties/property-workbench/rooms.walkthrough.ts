// Walkthrough only. Replace with the generated client (GET /rooms) and delete
// this file once the rooms contract merges.
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { LeasingService } from '../../../api/generated/client';
import type { BlockedAction, PropertyListItem } from '../../../api/generated/client/model';
import { listPropertiesQueryPageSizeMax } from '../../../api/generated/zod/leasing/leasing.zod';
import { ListPage, loadAllPages } from '../../../core/load-all-pages';

export type RoomType = 'suite' | 'shared' | 'apartment' | 'house' | 'parking';
export type RoomStatus = 'rentable' | 'inactive';

/** A room as the rooms list will answer it: field names agreed for the contract. */
export interface Room {
  id: string;
  propertyId: string;
  propertyDisplayName: string;
  number: string;
  type: RoomType;
  /** Empty when not filled in. */
  floor: string;
  /** In 0.01 坪; absent when not filled in. */
  areaHundredths?: number;
  status: RoomStatus;
  allowedActions: string[];
  blockedActions: BlockedAction[];
}

export interface ListRoomsParams {
  propertyId: string;
  page: number;
  pageSize: number;
}

/** Assumed largest page size of the rooms list, as for the other lists. */
export const roomPageSizeMax = 100;

type Sample = [number: string, type: RoomType, floor: string, area?: number, inactive?: boolean];

// Fifty rooms on five floors, already in room number order.
const fifty: Sample[] = Array.from({ length: 50 }, (_, i) => {
  const floor = Math.floor(i / 10) + 1;
  const number = `${floor}${String((i % 10) + 1).padStart(2, '0')}`;
  const type: RoomType = i >= 48 ? 'apartment' : i % 7 === 3 ? 'shared' : 'suite';
  return [number, type, `${floor} 樓`, 612 + ((i * 137) % 900), i === 13 || i === 26];
});

// Every type, a 20-character number, a parking space with neither floor nor
// area, a disabled room, in the order of LEASE-023 (numbers by size).
const mixed: Sample[] = [
  ['2F-2', 'suite', '2 樓', 825],
  ['2F-10', 'shared', '2 樓', 450, true],
  ['99', 'apartment', '9 樓', 2860],
  ['101', 'house', '1 樓', 4512],
  ['A2', 'suite', '3 樓', 700],
  ['A10', 'suite', '3 樓', 1050],
  ['B1景觀露台套房含獨立儲藏室及洗衣工作間', 'suite', '頂樓加蓋', 1838],
  ['車位2', 'parking', ''],
  ['車位10', 'parking', 'B1', 375],
];

function roomsOf(property: PropertyListItem, position: number): Room[] {
  const samples = position === 0 ? fifty : position === 1 ? [] : mixed;
  return samples.map(([number, type, floor, area, inactive], index) => ({
    id: `0193f0b0-0000-7000-8000-${String(position).padStart(4, '0')}${String(index).padStart(8, '0')}`,
    propertyId: property.id,
    propertyDisplayName: property.displayName,
    number,
    type,
    floor,
    ...(area === undefined ? {} : { areaHundredths: area }),
    status: inactive ? 'inactive' : 'rentable',
    allowedActions: [],
    blockedActions: [],
  }));
}

/**
 * Fixed rooms for the real properties, by their place in the property list:
 * the first has 50 rooms, the second none, every other one the mixed set.
 */
@Injectable({ providedIn: 'root' })
export class RoomWalkthrough {
  private readonly api = inject(LeasingService);

  listRooms({ propertyId, page, pageSize }: ListRoomsParams): Observable<ListPage<Room>> {
    return loadAllPages((n) =>
      this.api.listProperties({ page: n, pageSize: listPropertiesQueryPageSizeMax }),
    ).pipe(
      map((properties) => {
        const position = properties.findIndex((item) => item.id === propertyId);
        const all = position < 0 ? [] : roomsOf(properties[position], position);
        const start = (page - 1) * pageSize;
        return { items: all.slice(start, start + pageSize), page, pageSize, total: all.length };
      }),
    );
  }
}
