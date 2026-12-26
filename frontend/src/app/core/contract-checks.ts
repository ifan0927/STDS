import { inject, InjectionToken } from '@angular/core';
import { AbstractControl, FormArray, ValidationErrors } from '@angular/forms';
import { z } from 'zod';

import * as operations from '../api/generated/zod/index.zod';
import * as models from '../api/generated/zod/stdsApi.schemas.zod';

import { RowList } from './row-list';

export const generatedSchemas = new InjectionToken<ReadonlySet<unknown>>('generated schemas', {
  factory: () => new Set([...Object.values(models), ...Object.values(operations)]),
});

function rowSchema(field: z.ZodType): z.ZodType {
  while (
    field instanceof z.ZodOptional ||
    field instanceof z.ZodNullable ||
    field instanceof z.ZodDefault
  ) {
    const inner = field.unwrap();
    if (!(inner instanceof z.ZodType)) {
      break;
    }
    field = inner;
  }
  return field instanceof z.ZodArray && field.element instanceof z.ZodType ? field.element : field;
}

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

function isEmpty(value: unknown): boolean {
  return value == null || value === '';
}

// Match only the generated code-point patterns. The trimmed variant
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
  if (shape === `/^${point}{0,N}$/`) {
    return Array.from(value).length > repeated ? repeated : undefined;
  }
  if (shape === `/^${spaces}(${first}${point}{0,N}${spaces})?$/`) {
    const trimmed = value.replace(/^[ \u3000]+|[ \u3000]+$/g, '');
    return Array.from(trimmed).length > repeated + 1 ? repeated + 1 : undefined;
  }
  return undefined;
}

function messageFor(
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

/**
 * Create in a field initializer with the generated request schema and labels in
 * screen order. Bind blur(name) to each field host's focusout event, display
 * control.getError('contract') in nzErrorTip and call save(() => ...)
 * around the normal FormSubmission.send path. Keep the button bound to
 * submission.saving(). Values are in request format (e.g. ISO dates).
 * When switching records on the same page, call checks.reset() first, then
 * form.reset(value) because checks.reset() does not clear touched state.
 */
export function contractChecks<Shape extends Record<string, z.ZodType>>(
  schema: z.ZodObject<Shape>,
  controls: Record<keyof Shape, AbstractControl>,
  labels: Record<keyof Shape, string>,
  focus: (name: keyof Shape, index?: number) => void,
) {
  // A page can construct a structurally identical schema with different
  // limits. Only accept the very objects exported by the generator.
  if (!inject(generatedSchemas).has(schema)) {
    throw new Error('Expected a generated contract schema');
  }
  const names = Object.keys(labels) as (keyof Shape)[];

  let saveBlocked = false;

  const registered = new WeakSet<AbstractControl>();

  function fields(name: keyof Shape) {
    const parent = controls[name];
    const field = schema.shape[name];
    const list = parent instanceof FormArray;
    const item = list ? rowSchema(field) : field;
    const rows: AbstractControl[] = list ? parent.controls : [parent];
    return rows.map((control, i) => {
      const index = list ? i : undefined;
      function check(checkMissing: boolean): ValidationErrors | null {
        if (control.disabled || (parent instanceof RowList && parent.skips(control.value))) {
          return null;
        }
        const message = messageFor(item, labels[name], control.value, checkMissing);
        return message ? { contract: message } : null;
      }

      // Register new rows on their first blur or save. Indices can change,
      // so a validator always reads its own control.
      if (!registered.has(control)) {
        registered.add(control);
        control.addValidators(() => {
          if (control.hasError('contract') || (saveBlocked && isEmpty(control.value))) {
            return check(saveBlocked);
          }
          return null;
        });
      }
      return { name, index, control, check };
    });
  }

  type Field = ReturnType<typeof fields>[number];

  function show({ control, check }: Field, checkMissing: boolean): boolean {
    const error = check(checkMissing);
    if (error) {
      control.markAsTouched();
      control.setErrors({ ...control.errors, ...error });
    }
    return !!error;
  }

  names.forEach(fields);

  return {
    // Clear the previous record's hints before form.reset runs validators.
    reset(): void {
      saveBlocked = false;
      for (const { control } of names.flatMap(fields)) {
        if (control.hasError('contract')) {
          const errors = { ...control.errors };
          delete errors['contract'];
          control.setErrors(Object.keys(errors).length ? errors : null);
        }
      }
    },
    blur(name: keyof Shape, index?: number): void {
      const field = fields(name).find((entry) => entry.index === index);
      if (field) {
        show(field, false);
      }
    },
    save(send: () => void): void {
      const invalid = names.flatMap(fields).filter((field) => show(field, true));
      saveBlocked = invalid.length > 0;
      if (saveBlocked) {
        const { name, index } = invalid[0];
        focus(name, index);
        return;
      }
      send();
    },
  };
}
