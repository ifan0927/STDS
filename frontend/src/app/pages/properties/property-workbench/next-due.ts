import type { SelectableItem } from '../../../templates/selectable-list/selectable-list';

export interface NextDue {
  text: string;
  select: () => void;
}

export function remainingOrder(items: SelectableItem[], selected: string | null): string[] {
  const ids = items.map((item) => item.id);
  const index = ids.indexOf(selected ?? '');
  return index < 0 ? [] : [...ids.slice(index + 1), ...ids.slice(0, index)];
}
