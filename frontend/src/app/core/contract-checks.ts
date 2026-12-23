import { inject, InjectionToken } from '@angular/core';
import { AbstractControl, ValidationErrors } from '@angular/forms';
import { z } from 'zod';

import * as operations from '../api/generated/zod/index.zod';
import * as models from '../api/generated/zod/stdsApi.schemas.zod';

export const generatedSchemas = new InjectionToken<ReadonlySet<unknown>>('generated schemas', {
  factory: () => new Set([...Object.values(models), ...Object.values(operations)]),
});

function unwrapped(schema: z.core.$ZodType): z.core.$ZodType {
  while (schema instanceof z.ZodOptional || schema instanceof z.ZodNullable) {
    schema = schema.unwrap();
  }
  return schema;
}

function missing(schema: z.ZodType, label: string): string | undefined {
  const field = unwrapped(schema);
  if (field instanceof z.ZodEnum) {
    return `請選擇${label}`;
  }
  if (
    field instanceof z.ZodNumber ||
    field instanceof z.ZodDate ||
    field instanceof z.iso.ZodISODate ||
    field instanceof z.iso.ZodISODateTime ||
    (field instanceof z.ZodString &&
      (field.minLength === 1 || field.format === 'date' || field.format === 'datetime'))
  ) {
    return `請填寫${label}`;
  }
  return undefined;
}

function messageFor(
  schema: z.ZodType,
  label: string,
  value: unknown,
  saving: boolean,
): string | undefined {
  if (value == null || value === '') {
    return saving && !schema.safeParse(value).success ? missing(schema, label) : undefined;
  }

  const result = schema.safeParse(value);
  if (result.success) {
    return undefined;
  }
  for (const issue of result.error.issues) {
    switch (issue.code) {
      case 'too_small':
        if (issue.origin === 'string') {
          return `${label}至少 ${issue.minimum} 字`;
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
 * screen order. Bind blur(name) to each field's blur event, display
 * control.getError('contract') in nzErrorTip and call save(() => ...)
 * around the normal FormSubmission.send path. Keep the button bound to
 * submission.saving(). Values are in request format (e.g. ISO dates).
 */
export function contractChecks<Shape extends Record<string, z.ZodType>>(
  schema: z.ZodObject<Shape>,
  controls: Record<keyof Shape, AbstractControl>,
  labels: Record<keyof Shape, string>,
  focus: (name: keyof Shape) => void,
) {
  // A page can construct a structurally identical schema with different
  // limits. Only accept the very objects exported by the generator.
  if (!inject(generatedSchemas).has(schema)) {
    throw new Error('Expected a generated contract schema');
  }
  const names = Object.keys(labels) as (keyof Shape)[];

  function check(name: keyof Shape, saving: boolean): ValidationErrors | null {
    const control = controls[name];
    if (control.disabled) {
      return null;
    }
    const message = messageFor(schema.shape[name], labels[name], control.value, saving);
    return message ? { contract: message } : null;
  }

  for (const name of names) {
    // Angular runs validators on edits. Only recheck a visible error;
    // once fixed, a new error must wait for another blur or save.
    controls[name].addValidators((control) =>
      control.hasError('contract') ? check(name, false) : null,
    );
  }

  function show(name: keyof Shape, saving: boolean): boolean {
    const control = controls[name];
    const error = check(name, saving);
    if (error) {
      control.markAsTouched();
      control.setErrors({ ...control.errors, ...error });
    }
    return !!error;
  }

  return {
    blur(name: keyof Shape): void {
      show(name, false);
    },
    save(send: () => void): void {
      const invalid = names.filter((name) => show(name, true));
      if (invalid.length) {
        focus(invalid[0]);
        return;
      }
      send();
    },
  };
}
