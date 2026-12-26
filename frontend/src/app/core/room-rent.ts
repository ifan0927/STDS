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

export function rentRows(rents: readonly RentValue[]) {
  return (Object.keys(cycles) as RentCycle[]).map((cycle) => {
    const rent = rents.find((item) => item.cycle === cycle);
    return {
      cycle,
      rent: rent ? String(rent.monthlyRent) : '',
      months: String(rent ? rent.billingHalfMonths / 2 : limits[cycle]),
    };
  });
}

function parse(text: string): number {
  const decimal = text
    .trim()
    .replace(/[０-９]/g, (digit) => String.fromCharCode(digit.charCodeAt(0) - 0xfee0));
  if (!/^(?:(?:\d+|\d{1,3}(?:[,，]\d{3})+)(?:\.\d*)?|\.\d+)$/.test(decimal)) return NaN;
  // Reject extra precision before Number can round it to a valid half month.
  if (/\.\d\d*[1-9]/.test(decimal)) return NaN;
  return Number(decimal.replace(/[,，]/g, ''));
}

function monthsError(cycle: RentCycle, months: number): string {
  if (!Number.isInteger(months * 2) || months <= 0) return '以 0.5 個月為單位';
  if (months > limits[cycle]) return `最多 ${limits[cycle]} 個月`;
  return '';
}

export function checkRents(rows: ReturnType<typeof rentRows>) {
  const empty = rows.every((row) => !row.rent.trim());
  return rows.map(({ cycle, rent, months }) => {
    const offered = !!rent.trim();
    const monthlyRent = parse(rent);
    const count = parse(months);
    const validRent = Number.isSafeInteger(monthlyRent) && monthlyRent > 0;
    const monthIssue = offered && months.trim() ? monthsError(cycle, count) : '';
    const halfDollars =
      validRent && !monthIssue && months.trim() ? BigInt(monthlyRent) * BigInt(count * 2) : null;
    const fractional = halfDollars !== null && halfDollars % 2n !== 0n;
    return {
      cycle,
      label: cycles[cycle],
      value: halfDollars === null ? null : { cycle, monthlyRent, billingHalfMonths: count * 2 },
      amount: halfDollars === null ? missing : formatRentPreview(halfDollars),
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
          error: fractional ? '每期應繳要是整數元' : monthIssue,
        },
      ] as const,
    };
  });
}
