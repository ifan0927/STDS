import { z } from 'zod';

function minimumLength(label: string, minimum: number | bigint): string {
  return `${label}至少 ${minimum} 字`;
}

function missing(schema: z.ZodType, label: string, value: unknown): string | undefined {
  // A cleared widget can represent the same absence in different ways.
  if (['', null, undefined].some((empty) => schema.safeParse(empty).success)) {
    return undefined;
  }
  if (
    (schema instanceof z.ZodString || schema instanceof z.ZodStringFormat) &&
    schema.format !== 'date' &&
    schema.format !== 'datetime'
  ) {
    // ID selectors clear to null. Text inputs still follow minLength.
    // A pattern on a generated UUID changes its reported format to regex.
    if ((schema instanceof z.ZodUUID || schema.format === 'uuid') && value === null) {
      return `請選擇${label}`;
    }
    const minimum = schema.minLength ?? 0;
    if (minimum < 1) {
      return undefined;
    }
    if (minimum > 1) {
      return minimumLength(label, minimum);
    }
  }
  if (schema instanceof z.ZodEnum || schema instanceof z.ZodBoolean) {
    return `請選擇${label}`;
  }
  return `請填寫${label}`;
}

export function isEmpty(value: unknown): boolean {
  return value == null || value === '';
}

// Match only the generated trimmed code-point pattern. It
// counts one non-space code point before the repeated part.
function exceededLimit(pattern: string | undefined, value: string): number | undefined {
  const match = pattern?.match(/\{0,(\d+)\}/);
  if (!match || !pattern) return undefined;
  const shape = pattern.replace(match[0], '{0,N}');
  const pair = String.raw`[\uD800-\uDBFF][\uDC00-\uDFFF]`;
  const point = String.raw`([^\uD800-\uDFFF]|${pair})`;
  const first = String.raw`([^\uD800-\uDFFF \u3000]|${pair})`;
  const spaces = String.raw`[ \u3000]*`;
  const repeated = Number(match[1]);
  if (shape === `/^${spaces}(${first}${point}{0,N}${spaces})?$/`) {
    const trimmed = value.replace(/^[ \u3000]+|[ \u3000]+$/g, '');
    return Array.from(trimmed).length > repeated + 1 ? repeated + 1 : undefined;
  }
  return undefined;
}

export function messageFor(
  schema: z.ZodType,
  label: string,
  value: unknown,
  checkMissing: boolean,
): string | undefined {
  if (isEmpty(value)) {
    return checkMissing ? missing(schema, label, value) : undefined;
  }

  const result = schema.safeParse(value);
  if (result.success) {
    return undefined;
  }
  for (const issue of result.error.issues) {
    switch (issue.code) {
      case 'too_small':
        if (issue.origin === 'string') {
          return minimumLength(label, issue.minimum);
        }
        if (issue.origin === 'number') {
          return `${label}不可小於 ${issue.minimum}`;
        }
        break;
      case 'too_big':
        if (issue.origin === 'string') {
          return `${label}最多 ${issue.maximum} 字`;
        }
        if (issue.origin === 'number') {
          return `${label}不可大於 ${issue.maximum}`;
        }
        break;
      case 'invalid_format':
        if (issue.format === 'regex' && typeof value === 'string') {
          const limit = exceededLimit(issue.pattern, value);
          if (limit !== undefined) {
            return `${label}最多 ${limit} 字`;
          }
        }
        if (issue.format === 'email') {
          break;
        }
        return `${label}格式不正確`;
      case 'invalid_type':
      case 'invalid_value':
        return `${label}格式不正確`;
    }
  }
  return undefined;
}
