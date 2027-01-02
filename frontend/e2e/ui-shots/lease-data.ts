import { addMonths, formatISO, parseISO, subDays } from 'date-fns';
import type {
  Party,
  RentPreview,
  RoomRent,
  WorkbenchRoom,
  WorkbenchRow,
  FieldError,
} from '../../src/app/api/generated/client/model';

export const roomId = '0193f0a0-0000-7000-8000-000000000001';
const prices: RoomRent[] = [
  { cycle: 'annual', monthlyRent: 5500, billingHalfMonths: 22, amountDue: 60500 },
  { cycle: 'semiannual', monthlyRent: 5600, billingHalfMonths: 11, amountDue: 30800 },
  { cycle: 'quarterly', monthlyRent: 5700, billingHalfMonths: 6, amountDue: 17100 },
  { cycle: 'monthly', monthlyRent: 5800, billingHalfMonths: 2, amountDue: 5800 },
];
export const beforeStart: FieldError = {
  field: 'endDate',
  code: 'leasing.lease_end_before_start',
  message: '到期日不可早於起租日',
};
function occupied(
  room: WorkbenchRoom,
  tenantName: string,
  year: number,
  daysToEnd: number,
): WorkbenchRow {
  return {
    room,
    allowedActions: [],
    lease: {
      id: '0193f0a0-0000-7000-8000-00000000' + year,
      tenantName,
      startDate: `${year - 1}-12-27`,
      endDate: `${year}-12-26`,
      daysToEnd,
      status: daysToEnd < 0 ? 'expired' : 'active',
      hasNext: year < 2027,
    },
  };
}

export function leaseData(key: string) {
  const options: Record<string, RoomRent[]> = {
    '1': [prices[0], prices[3]],
    '3': [prices[3]],
    '6': [],
    '7': prices.slice(0, 3),
  };
  const room: WorkbenchRoom = {
    id: roomId,
    propertyId: '0193f0a0-0000-7000-8000-000000000002',
    propertyDisplayName: '和安大樓',
    number: 'A01',
    status: key === '4' ? 'inactive' : 'rentable',
  };
  const items: WorkbenchRow[] =
    key === '3'
      ? [
          occupied(room, '林美月', 2025, -366),
          occupied(room, '陳小華', 2026, -1),
          occupied(room, '王小明', 2027, 364),
        ]
      : [{ room, allowedActions: [] }];
  return {
    room: { ...room, hasMeter: true, voidedLeases: [], rents: options[key] ?? prices },
    property: { status: key === '5' ? 'ended' : 'managed' },
    rows: { items, page: 1, pageSize: 100, total: items.length },
  };
}

export function result(
  count: number,
  totalAmount: number,
  start = '2026-12-27',
  partial = false,
  annual = false,
): RentPreview {
  const date = (value: Date) => formatISO(value, { representation: 'date' });
  const periods = Array.from({ length: count }, (_, i) => {
    const from = addMonths(parseISO(start), i);
    const startDate = date(from);
    const short = partial && i === count - 1;
    const endDate = short ? startDate : date(subDays(addMonths(from, annual ? 12 : 1), 1));
    return {
      startDate,
      endDate,
      dueDate: startDate,
      partial: short,
      amountDue: short ? 193 : annual ? 60500 : 5800,
    };
  });
  return { periods, totalAmount, billingHalfMonths: annual ? 22 : 2, allowedActions: [] };
}

export const customer: Party = {
  id: '0193f0a0-0000-7000-8000-000000000003',
  name: '林欣怡',
  category: 'person',
  phones: ['0912-345-678', '02-2345-6789'],
  identityType: 'national_id',
  identityDisplay: 'A12*****89',
  allowedActions: ['leasing.party.update'],
  blockedActions: [],
};
