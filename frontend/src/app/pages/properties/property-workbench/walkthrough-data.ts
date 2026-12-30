import { addMonths, addDays, formatISO, parseISO } from 'date-fns';
import type { LeaseDetails, Room, WorkbenchRow } from '../../../api/generated/client/model';
import { Charge } from '../../../lease-fields/collection';
import { taipeiToday } from '../../../lease-fields/deposit-fields-model';

const date = (day: Date) => formatISO(day, { representation: 'date' });
const id = (n: number) => '0193f0b0-0000-7000-8000-' + String(n).padStart(12, '0');
export const properties = ['和安大樓', '青山公寓'].map((displayName, i) => ({
  displayName,
  id: id(501 + i),
  status: 'managed',
  allowedActions: [],
  blockedActions: [],
}));

export interface Payment {
  charge: Charge;
  date: string;
  method: string;
  amount: number;
  settle: boolean;
  reason?: string;
  voided?: string;
}

export function example(n: number) {
  const property = properties[n < 45 ? 0 : 1];
  const roomNumber = n === 64 ? 63 : n;
  const room: Room = {
    id: id(roomNumber),
    number: 'A' + String(roomNumber).padStart(2, '0'),
    propertyId: property.id,
    propertyDisplayName: property.displayName,
    type: 'suite',
    status: 'rentable',
    floor: '2 樓',
    note: '',
    rents: [],
    facilities: [],
    allowedActions: [],
    blockedActions: [],
  };
  const today = parseISO(taipeiToday());
  const days =
    n === 7
      ? 65
      : n === 5 || n === 6
        ? 70
        : n < 25
          ? 52
          : n < 45
            ? 20
            : n < 64
              ? 3
              : n === 64
                ? 0
                : -5;
  const start = n === 14 ? addDays(addMonths(today, -1), -2) : addDays(today, -days);
  const quarterly = n === 5 || n === 6;
  const amountDue = quarterly ? 17250 : 5800;
  const months = quarterly ? 3 : 1;
  const length = n === 13 ? 240 : n === 14 || n === 65 || n === 63 ? 1 : 12;
  const period = (i: number) => addMonths(start, i * months);
  const charges: Charge[] = Array.from({ length }, (_, i) => {
    const due = date(period(i));
    return {
      item: quarterly ? '季繳租金' : '月繳租金',
      period: due + ' 至 ' + date(addDays(period(i + 1), -1)),
      due,
      original: amountDue,
      amount: amountDue,
      paid: 0,
      settled: false,
    };
  });
  if (n === 9) charges[0].amount = 5500;
  if (n === 10) charges[0].amount = 0;
  if (n === 45)
    charges.unshift({
      item: '押金',
      period: '',
      due: date(start),
      amount: 11600,
      original: 11600,
      paid: 0,
      settled: false,
    });
  const records: Payment[] = [];
  function receive(charge: Charge, amount: number, settle = false) {
    charge.paid += amount;
    charge.settled = settle;
    records.push({ charge, amount, settle, date: taipeiToday(), method: '匯款' });
  }
  if (n === 8 || n === 11) receive(charges[0], 5000, n === 11);
  if (n === 65) receive(charges[0], 5800);
  if (n === 13) {
    for (let i = 0; i < 28; i++) receive(charges[0], 150);
    for (let i = 0; i < 2; i++)
      records.push({ ...records[0], reason: '重複收款', voided: taipeiToday() });
  }
  const end =
    n === 14 ? addDays(today, -3) : n === 63 ? addDays(today, -1) : addDays(period(length), -1);
  if (n === 14 || n === 63) charges[0].period = date(start) + ' 至 ' + date(end);
  const tenantName =
    n === 5 ? '王小明' : n === 6 ? '陳小華' : n === 12 ? '林秀'.repeat(25) : '張家安' + n;
  const detail: LeaseDetails = {
    room,
    id: id(1000 + n),
    startDate: date(start),
    endDate: date(end),
    daysToEnd: (Date.parse(date(end)) - Date.parse(taipeiToday())) / 86400000,
    status: days < 0 ? 'upcoming' : n === 14 || n === 63 ? 'expired' : 'active',
    tenant: {
      id: id(2000 + n),
      name: tenantName,
      phones: ['0912-345-678'],
      identityType: 'national_id',
      identityDisplay: 'A******123',
    },
    cycle: quarterly ? 'quarterly' : 'monthly',
    amountDue,
    monthlyRent: amountDue / months,
    billingHalfMonths: months * 2,
    deposit: {
      amount: n === 45 ? 11600 : 0,
      dueDate: date(start),
      receivedAmount: 0,
      receipts: [],
    },
    rentCharges: [],
    rentTotalAmount: 0,
    otherLeases: [],
    allowedActions: [],
    blockedActions: [],
  };
  const row: WorkbenchRow = { room, allowedActions: [] };
  if (n <= 66) row.lease = { ...detail, tenantName, hasNext: n === 63 };
  return { row, detail, charges, records };
}

export type Example = ReturnType<typeof example>;
