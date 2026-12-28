// Walkthrough only. Replace both reads and the simulated calculator with the generated client.
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable } from '@angular/core';
import { addMonths, differenceInCalendarDays, subDays } from 'date-fns';
import { NEVER, Observable, of, throwError } from 'rxjs';
import type {
  FieldError,
  PreviewRentPeriodsParams,
  Problem,
  RentPreview,
  Room,
  RoomRent,
  WorkbenchLease,
} from '../../../api/generated/client/model';
import { calendarDate, pickerDate } from '../../../core/format';

export type RoomData = Pick<Room, 'id' | 'propertyDisplayName' | 'number' | 'status' | 'rents'> & {
  ended: boolean;
  leases: Pick<WorkbenchLease, 'tenantName' | 'endDate' | 'hasNext'>[];
};
const annual: RoomRent = {
  cycle: 'annual',
  monthlyRent: 5500,
  billingHalfMonths: 22,
  amountDue: 60500,
};
const monthly: RoomRent = {
  cycle: 'monthly',
  monthlyRent: 5800,
  billingHalfMonths: 2,
  amountDue: 5800,
};
const all: RoomRent[] = [
  annual,
  { cycle: 'semiannual', monthlyRent: 5600, billingHalfMonths: 11, amountDue: 30800 },
  { cycle: 'quarterly', monthlyRent: 5700, billingHalfMonths: 6, amountDue: 17100 },
  monthly,
];
const prices = new Map<string, RoomRent[]>([
  ['1', [annual, monthly]],
  ['2', all],
  ['3', [monthly]],
  ['4', [monthly]],
  ['5', [monthly]],
  ['6', []],
  ['7', all.slice(0, -1)],
  ['failure', [monthly]],
  ['loading', [monthly]],
]);

function reject(errors: FieldError[]) {
  const error: Problem = {
    type: 'about:blank',
    status: 400,
    code: errors[0].code,
    title: '請檢查租約欄位',
    errors,
  };
  return throwError(
    () =>
      new HttpErrorResponse({
        error,
        status: 400,
        headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
      }),
  );
}

function room(id: string): Observable<RoomData | undefined> {
  const rents = prices.get(id);
  return of(
    rents && {
      id,
      rents,
      propertyDisplayName: '和安大樓',
      number: 'A0' + (Number(id) || 1),
      status: id === '4' ? 'inactive' : 'rentable',
      ended: id === '5',
      leases:
        id === '3'
          ? [
              { tenantName: '王小明', endDate: '2027-12-26', hasNext: false },
              { tenantName: '陳小華', endDate: '2026-12-26', hasNext: true },
            ]
          : [],
    },
  );
}

function preview(
  id: string,
  { startDate, endDate, cycle, monthlyRent }: PreviewRentPeriodsParams,
): Observable<RentPreview> {
  if (id === 'failure') return throwError(() => new Error());
  if (id === 'loading') return NEVER;
  const { billingHalfMonths } = prices.get(id)!.find((price) => price.cycle === cycle)!;
  const full = (monthlyRent * billingHalfMonths) / 2;
  const start = pickerDate(startDate)!;
  const boundary = (month: number) => addMonths(start, month);
  const errors: FieldError[] = [];
  if (endDate < startDate)
    errors.push({
      field: 'endDate',
      code: 'leasing.lease_end_before_start',
      message: '到期日不可早於起租日',
    });
  if (endDate >= calendarDate(boundary(240)))
    errors.push({ field: 'endDate', code: 'leasing.lease_too_long', message: '租期最長 20 年' });
  if (!Number.isInteger(full))
    errors.push({
      field: 'monthlyRent',
      code: 'leasing.lease_due_not_whole',
      message: '每期應繳必須是整數元，請調整月租金',
    });
  if (errors.length) return reject(errors);

  const step = { monthly: 1, quarterly: 3, semiannual: 6, annual: 12 }[cycle];
  const periods: RentPreview['periods'] = [];
  const end = pickerDate(endDate)!;
  for (let i = 0; boundary(i) <= end; i += step) {
    const dueDate = calendarDate(boundary(i));
    const last = subDays(boundary(i + step), 1);
    const partial = end < last;
    let amountDue = full;
    if (partial) {
      let month = i;
      while (subDays(boundary(month + 1), 1) <= end) month++;
      const days = differenceInCalendarDays(end, boundary(month)) + 1;
      const daily = Math.min(monthlyRent, days * Math.round(monthlyRent / 30));
      amountDue = Math.min(full, (month - i) * monthlyRent + daily);
    }
    periods.push({
      startDate: dueDate,
      endDate: partial ? endDate : calendarDate(last),
      dueDate,
      partial,
      amountDue,
    });
  }
  const totalAmount = periods.reduce((sum, p) => sum + p.amountDue, 0);
  return of({ billingHalfMonths, periods, totalAmount, allowedActions: [] });
}

@Injectable({ providedIn: 'root' })
export class LeaseSource {
  readonly room = room;
  readonly preview = preview;
}
