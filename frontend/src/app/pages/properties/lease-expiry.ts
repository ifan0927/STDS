import { addMonths, getDaysInMonth, isLastDayOfMonth, setDate, subDays } from 'date-fns';
import { calendarDate } from '../../core/format';

export function defaultExpiry(start: Date, anchorDay?: number) {
  let anniversary = addMonths(start, 12);
  // Restore the original billing day when a short month clipped it.
  if (anchorDay !== undefined && start.getDate() < anchorDay && isLastDayOfMonth(start)) {
    anniversary = setDate(anniversary, Math.min(anchorDay, getDaysInMonth(anniversary)));
  }
  return calendarDate(subDays(anniversary, 1));
}
