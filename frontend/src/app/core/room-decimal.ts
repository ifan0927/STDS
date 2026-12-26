// Keep decimal places for an exact preview even when the input breaks a rule.
export function parse(text: string) {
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
