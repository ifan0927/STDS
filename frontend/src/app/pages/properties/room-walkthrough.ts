import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import {
  BehaviorSubject,
  combineLatest,
  filter,
  map,
  of,
  throwError,
  timer,
  type Observable,
} from 'rxjs';
import { LeasingService } from '../../api/generated/client';
import type {
  PropertyListItem,
  Room,
  RoomListItem,
  RoomUpdate,
} from '../../api/generated/client/model';
import { CurrentUser } from '../../core/current-user';

const propertyId = '0193f111-0000-7000-8000-000000000001';
const ended: PropertyListItem = {
  id: propertyId,
  displayName: '山景大樓',
  status: 'ended',
  address: '松山路 12 號',
  landlordId: propertyId,
  landlordName: '山景置業',
  allowedActions: [],
  blockedActions: [{ action: 'leasing.room.create', reason: '此物業已結束代管，不能新增房間' }],
};
const remove = 'leasing.room.delete';
const blocked = { action: remove, reason: '已有租約或抄表紀錄，不能刪除' };
const update = 'leasing.room.update';
const deactivate = 'leasing.room.deactivate';
const restore = 'leasing.room.restore';

function sample(number: string, admin: boolean): Room {
  return {
    id: '0193f111-0000-7000-8000-000000000' + number,
    propertyId,
    propertyDisplayName: ended.displayName,
    number,
    type: 'suite',
    floor: '2 樓',
    status: 'rentable',
    areaHundredths: 825,
    note: '',
    facilities: [],
    rents: [{ cycle: 'monthly', monthlyRent: 8500, billingHalfMonths: 2, amountDue: 8500 }],
    allowedActions: admin && number !== '204' ? [update, deactivate, remove] : [update, deactivate],
    blockedActions: admin && number === '204' ? [blocked] : [],
  };
}

function failure(status: number, title: string) {
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: { type: 'about:blank', status, title, code: 'internal' },
  });
}
const unavailable = '暫時無法操作房間，請稍後再試。';
const missing = '找不到此房間';

// Temporary backend for the walkthrough. Keep real records on the generated client.
@Injectable({ providedIn: 'root' })
export class RoomWalkthrough {
  private readonly api = inject(LeasingService);
  private readonly user = inject(CurrentUser);
  private readonly samples = this.user.can(update)
    ? ['203', '204', '205'].map((number) =>
        sample(number, this.user.profile?.()?.roles.includes('admin') ?? false),
      )
    : [];
  private readonly rooms = new BehaviorSubject(this.samples);
  private failOnce = true;

  properties(items: PropertyListItem[]) {
    return this.samples.length ? [ended, ...items] : items;
  }

  list(id: string, q: string, load: () => Observable<RoomListItem[]>) {
    if (!this.samples.length || (id && id !== propertyId)) return load();
    const real = id ? of([]) : load();
    return combineLatest([this.rooms, real]).pipe(
      map(([rooms, items]) => [...rooms.filter((room) => room.number.includes(q)), ...items]),
    );
  }

  getRoom(id: string) {
    const key = id.toLowerCase();
    if (!this.samples.some((room) => room.id === key)) return this.api.getRoom(id);
    if (!this.rooms.getValue().some((room) => room.id === key))
      return throwError(() => failure(404, missing));
    return this.rooms.pipe(
      map((rooms) => rooms.find((room) => room.id === key)),
      filter((room) => room !== undefined),
    );
  }

  act(room: Room, action: string) {
    return timer(350).pipe(
      map(() => {
        if (this.failOnce && room.id.endsWith('205')) {
          this.failOnce = false;
          throw failure(500, unavailable);
        }
        if (!this.rooms.getValue().includes(room) || !room.allowedActions.includes(action))
          throw failure(404, missing);
        const remaining = this.rooms.getValue().filter((item) => item !== room);
        if (action === remove) this.rooms.next(remaining);
        else {
          const inactive = action === deactivate;
          this.replace(room, {
            ...room,
            status: inactive ? 'inactive' : 'rentable',
            allowedActions: room.allowedActions.map((value) =>
              value === action ? (inactive ? restore : deactivate) : value,
            ),
          });
        }
      }),
    );
  }

  save(id: string, body: RoomUpdate, devices: { value: string; label: string }[]) {
    const room = this.rooms.getValue().find((item) => item.id === id);
    if (!room) return this.api.updateRoom(id, body);
    const record: Room = {
      ...room,
      number: body.number,
      type: body.type,
      areaHundredths: body.areaHundredths,
      floor: body.floor ?? '',
      note: body.note ?? '',
      rents: (body.rents ?? []).map((rent) => ({
        ...rent,
        amountDue: (rent.monthlyRent * rent.billingHalfMonths) / 2,
      })),
      facilities: devices
        .filter((item) => body.facilityIds?.includes(item.value))
        .map((item) => ({ id: item.value, name: item.label, status: 'active' })),
    };
    this.replace(room, record);
    return of(record);
  }

  private replace(room: Room, next: Room) {
    this.rooms.next(this.rooms.getValue().map((item) => (item === room ? next : item)));
  }
}
