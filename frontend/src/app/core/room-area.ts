import { newRoomAreaHundredthsMax } from '../api/generated/zod/stdsApi.schemas.zod';
import { formatAreaLimit } from './format';
import { parse } from './room-decimal';

export function checkArea(text: string) {
  if (!text.trim()) return { value: null, error: null };
  const decimal = parse(text);
  if (!decimal || decimal.value <= 0 || decimal.places > 2) {
    return { value: null, error: '坪數須為大於 0 的數字，最多兩位小數' };
  }
  const units = decimal.units * 10n ** BigInt(2 - decimal.places);
  if (units > newRoomAreaHundredthsMax) {
    return { value: null, error: `坪數不可大於 ${formatAreaLimit(newRoomAreaHundredthsMax)}` };
  }
  return { value: Number(units), error: null };
}
