import { inject, InjectionToken } from '@angular/core';
import { AbstractControl, ValidationErrors } from '@angular/forms';
import { z } from 'zod';

import * as operations from '../api/generated/zod/index.zod';
import * as models from '../api/generated/zod/stdsApi.schemas.zod';

export const generatedSchemas = new InjectionToken<ReadonlySet<unknown>>('generated schemas', {
  factory: () => new Set([...Object.values(models), ...Object.values(operations)]),
});

function minimumLength(label: string, minimum: number | bigint): string {
  return `${label}至少 ${minimum} 字`;
}

function missing(schema: z.ZodType, label: string): string | undefined {
  // A cleared widget can represent the same absence in different ways.
  if (['', null, undefined].some((empty) => schema.safeParse(empty).success)) {
    return undefined;
  }
  if (
    (schema instanceof z.ZodString || schema instanceof z.ZodStringFormat) &&
    schema.format !== 'date' &&
    schema.format !== 'datetime'
  ) {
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

function messageFor(
  schema: z.ZodType,
  label: string,
  value: unknown,
  checkMissing: boolean,
): string | undefined {
  if (isEmpty(value)) {
    return checkMissing ? missing(schema, label) : undefined;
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
  focus: (name: keyof Shape) => void,
) {
  // A page can construct a structurally identical schema with different
  // limits. Only accept the very objects exported by the generator.
  if (!inject(generatedSchemas).has(schema)) {
    throw new Error('Expected a generated contract schema');
  }
  const names = Object.keys(labels) as (keyof Shape)[];

  let saveBlocked = false;

  function check(name: keyof Shape, checkMissing: boolean): ValidationErrors | null {
    const control = controls[name];
    if (control.disabled) {
      return null;
    }
    const message = messageFor(schema.shape[name], labels[name], control.value, checkMissing);
    return message ? { contract: message } : null;
  }

  for (const name of names) {
    // After a blocked save, clearing a corrected field must bring back
    // its missing message. New nonempty errors still wait for blur.
    controls[name].addValidators((control) => {
      if (control.hasError('contract') || (saveBlocked && isEmpty(control.value))) {
        return check(name, saveBlocked);
      }
      return null;
    });
  }

  function show(name: keyof Shape, checkMissing: boolean): boolean {
    const control = controls[name];
    const error = check(name, checkMissing);
    if (error) {
      control.markAsTouched();
      control.setErrors({ ...control.errors, ...error });
    }
    return !!error;
  }

  return {
    // Clear the previous record's hints before form.reset runs validators.
    reset(): void {
      saveBlocked = false;
      for (const name of names) {
        const control = controls[name];
        if (control.hasError('contract')) {
          const errors = { ...control.errors };
          delete errors['contract'];
          control.setErrors(Object.keys(errors).length ? errors : null);
        }
      }
    },
    blur(name: keyof Shape): void {
      show(name, false);
    },
    save(send: () => void): void {
      const invalid = names.filter((name) => show(name, true));
      saveBlocked = invalid.length > 0;
      if (saveBlocked) {
        focus(invalid[0]);
        return;
      }
      send();
    },
  };
}
