import { addMonths, formatISO, parseISO, subDays } from 'date-fns';
import type { RentPreview, RoomRent } from '../../src/app/api/generated/client/model';

export const roomId = '0193f0a0-0000-7000-8000-000000000001';
const prices: RoomRent[] = [
  { cycle: 'annual', monthlyRent: 5500, billingHalfMonths: 22, amountDue: 60500 },
  { cycle: 'semiannual', monthlyRent: 5600, billingHalfMonths: 11, amountDue: 30800 },
  { cycle: 'quarterly', monthlyRent: 5700, billingHalfMonths: 6, amountDue: 17100 },
  { cycle: 'monthly', monthlyRent: 5800, billingHalfMonths: 2, amountDue: 5800 },
];
export function leaseData(key: string) {
  const options: Record<string, RoomRent[]> = {
    '1': [prices[0], prices[3]],
    '3': [prices[3]],
    '6': [],
    '7': prices.slice(0, 3),
  };
  const room = {
    id: roomId,
    propertyId: '0193f0a0-0000-7000-8000-000000000002',
    propertyDisplayName: '和安大樓',
    number: 'A01',
    status: key === '4' ? 'inactive' : 'rentable',
    rents: options[key] ?? prices,
  };
  const items =
    key === '3'
      ? [
          { room, lease: { tenantName: '王小明', endDate: '2027-12-26', hasNext: false } },
          { room, lease: { tenantName: '陳小華', endDate: '2026-12-26', hasNext: true } },
        ]
      : [{ room }];
  return {
    room,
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
