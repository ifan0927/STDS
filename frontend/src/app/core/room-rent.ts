import type { RentCycle, RoomRent } from '../api/generated/client/model';
import { formatRentPreview, missing } from './format';

export const cycles: Record<RentCycle, string> = {
  annual: '年繳',
  semiannual: '半年繳',
  quarterly: '季繳',
  monthly: '月繳',
};

export type RentValue = Omit<RoomRent, 'amountDue'>;
const limits: Record<RentCycle, number> = { annual: 12, semiannual: 6, quarterly: 3, monthly: 1 };

const cycleOrder = Object.keys(cycles) as RentCycle[];

export function rentPayload(rents: readonly RoomRent[]): RentValue[] {
  return cycleOrder.flatMap((cycle) => {
    const rent = rents.find((item) => item.cycle === cycle);
    return rent
      ? [{ cycle, monthlyRent: rent.monthlyRent, billingHalfMonths: rent.billingHalfMonths }]
      : [];
  });
}

export function rentRows(rents: readonly RentValue[]) {
  return cycleOrder.map((cycle) => {
    const rent = rents.find((item) => item.cycle === cycle);
    return {
      cycle,
      rent: rent ? String(rent.monthlyRent) : '',
      months: String(rent ? rent.billingHalfMonths / 2 : limits[cycle]),
    };
  });
}

// Keep decimal places for an exact preview even when the input breaks a rule.
function parse(text: string) {
  const decimal = text
    .trim()
    .replace(/[０-９．，]/g, (char) => String.fromCharCode(char.charCodeAt(0) - 0xfee0));
  if (!/^[+-]?(?:(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d*)?|\.\d+)$/.test(decimal)) return null;
  const normalized = decimal.replace(/,/g, '');
  const value = Number(normalized);
  if (!Number.isFinite(value)) return null;
  const fraction = normalized.split('.')[1] ?? '';
  return {
    value,
    units: BigInt(normalized.replace('.', '')),
    places: fraction.length,
    precision: fraction.replace(/0+$/, '').length,
  };
}

function monthsError(cycle: RentCycle, months: ReturnType<typeof parse>): string {
  if (!months || months.precision > 1 || !Number.isInteger(months.value * 2) || months.value <= 0) {
    return '以 0.5 個月為單位';
  }
  if (months.value > limits[cycle]) return `最多 ${limits[cycle]} 個月`;
  return '';
}

export function checkRents(rows: ReturnType<typeof rentRows>) {
  const empty = rows.every((row) => !row.rent.trim());
  return rows.map(({ cycle, rent, months }) => {
    const offered = !!rent.trim();
    const price = parse(rent);
    const count = parse(months);
    const validRent =
      price && price.precision === 0 && Number.isSafeInteger(price.value) && price.value > 0;
    const monthIssue = offered && months.trim() ? monthsError(cycle, count) : '';
    const preview =
      price && count
        ? formatRentPreview(price.units * count.units, price.places + count.places)
        : null;
    const fractional = preview?.fractional ?? false;
    return {
      cycle,
      label: cycles[cycle],
      value:
        validRent && count && !monthIssue
          ? { cycle, monthlyRent: price.value, billingHalfMonths: count.value * 2 }
          : null,
      amount: preview?.amount ?? missing,
      fractional,
      fields: [
        {
          key: 'rent',
          label: '月租金',
          header: '月租金（元）',
          span: 8,
          text: rent,
          required: empty && cycle === 'annual' ? '至少填一種繳法' : '',
          error: offered && !validRent ? '請填大於 0 的整數' : '',
        },
        {
          key: 'months',
          label: '計費月數',
          header: '計費月數',
          span: 6,
          text: months,
          required: offered && !months.trim() ? '請填寫計費月數' : '',
          error: monthIssue || (validRent && fractional ? '每期應繳要是整數元' : ''),
        },
      ] as const,
    };
  });
}
