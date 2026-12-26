import { parse } from './room-decimal';

export function checkArea(text: string) {
  if (!text.trim()) return { value: null, error: null };
  const decimal = parse(text);
  if (!decimal || decimal.value <= 0 || decimal.places > 2) {
    return { value: null, error: '請填大於 0 的數字，最多兩位小數' };
  }
  return { value: Number(decimal.units * 10n ** BigInt(2 - decimal.places)), error: null };
}
