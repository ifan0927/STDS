import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { of, throwError } from 'rxjs';
import type { PropertyListItem, Room } from '../../api/generated/client/model';
import type { RentValue } from '../../core/room-rent';

export type RoomDraft = Pick<Room, 'propertyId' | 'number' | 'type'> & { rents: RentValue[] };

function duplicate() {
  const code = 'duplicate';
  return new HttpErrorResponse({
    status: 409,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: {
      type: 'about:blank',
      status: 409,
      code,
      operationRefused: true,
      title: '無法新增房間，請修正房號。',
      errors: [{ field: 'number', code, message: '這個物業已有相同房號' }],
    },
  });
}

const parkingNumber = '車位2';
const lostReply = '失聯';

@Injectable()
export class WalkthroughRooms {
  private rooms: Room[] = [];
  private readonly saved = new Map<string, Room>();

  seed(first?: PropertyListItem) {
    if (!first || this.rooms.length) return;
    this.rooms = Array.from({ length: 50 }, (_, i): Room => ({
      id: '0193f0b0-0000-7000-8000-' + String(i).padStart(12, '0'),
      propertyId: first.id,
      propertyDisplayName: first.displayName,
      number: i === 49 ? parkingNumber : String(101 + i),
      type: i === 49 ? 'parking' : 'suite',
      floor: '',
      status: i === 1 ? 'inactive' : 'rentable',
      rents:
        i === 0
          ? [{ cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23, amountDue: 92000 }]
          : [],
      facilities: [],
      note: '',
      allowedActions: [],
      blockedActions: [],
    }));
  }

  list(property: string, query: string) {
    return of(
      this.rooms.filter(
        ({ propertyId, number }) =>
          (!property || property === propertyId) &&
          number.toLowerCase().includes(query.toLowerCase()),
      ),
    );
  }

  get(id: string) {
    return of(this.rooms.find((room) => room.id === id)!);
  }

  create(body: RoomDraft, key: string, propertyDisplayName: string) {
    const saved = this.saved.get(key);
    if (saved) return of(saved);
    if (
      this.rooms.some((room) => room.propertyId === body.propertyId && room.number === body.number)
    ) {
      return throwError(duplicate);
    }
    const room: Room = {
      ...body,
      id: crypto.randomUUID(),
      propertyDisplayName,
      status: 'rentable',
      floor: '',
      facilities: [],
      note: '',
      allowedActions: [],
      blockedActions: [],
      rents: body.rents.map((rent) => ({
        ...rent,
        amountDue: (rent.monthlyRent * rent.billingHalfMonths) / 2,
      })),
    };
    const last = this.rooms.map((item) => item.propertyId).lastIndexOf(body.propertyId);
    this.rooms.splice(last < 0 ? this.rooms.length : last + 1, 0, room);
    this.saved.set(key, room);
    if (body.number === lostReply) return throwError(() => new HttpErrorResponse({ status: 0 }));
    return of(room);
  }
}
