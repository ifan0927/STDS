import { inject, InjectionToken } from '@angular/core';
import { AbstractControl, FormArray, ValidationErrors } from '@angular/forms';
import { z } from 'zod';

import * as operations from '../api/generated/zod/index.zod';
import * as models from '../api/generated/zod/stdsApi.schemas.zod';

import { isEmpty, messageFor } from './contract-messages';
import { RowList } from './row-list';

export const generatedSchemas = new InjectionToken<ReadonlySet<unknown>>('generated schemas', {
  factory: () => new Set([...Object.values(models), ...Object.values(operations)]),
});

function unwrap(field: z.ZodType): z.ZodType {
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
  return field;
}

function rowSchema(schema: z.ZodType): z.ZodType {
  const field = unwrap(schema);
  return field instanceof z.ZodArray && field.element instanceof z.ZodType ? field.element : field;
}

function resolveField(
  schema: z.ZodObject,
  controls: Record<string, AbstractControl>,
  name: string,
) {
  let field: z.ZodType = schema;
  const path = name.split('.');
  for (const key of path) {
    const object = unwrap(field);
    if (!(object instanceof z.ZodObject) || !Object.hasOwn(object.shape, key)) {
      throw new Error(`Unknown contract field: ${name}`);
    }
    field = object.shape[key];
  }
  const [root, ...rest] = path;
  const first = Object.hasOwn(controls, root) ? controls[root] : undefined;
  const parent = rest.length ? first?.get(rest) : first;
  if (!parent) {
    throw new Error(`Unknown form field: ${name}`);
  }
  return { parent, field };
}

/**
 * Create in a field initializer with the generated request schema and labels in
 * screen order. Bind blur(name) to each field host's focusout event, use
 * <app-field-errors [control]="control" /> in nzErrorTip and call save(() => ...)
 * around the normal FormSubmission.send path. Keep the button bound to
 * submission.saving(). Values are in request format (e.g. ISO dates).
 * When switching records on the same page, call checks.reset() first, then
 * form.reset(value) because checks.reset() does not clear touched state.
 */
export function contractChecks<
  Shape extends Record<string, z.ZodType>,
  Name extends string = keyof Shape & string,
>(
  schema: z.ZodObject<Shape>,
  controls: Record<string, AbstractControl>,
  labels: Record<NoInfer<Name>, string>,
  focus: (name: NoInfer<Name>, index?: number) => void,
) {
  // A page can construct a structurally identical schema with different
  // limits. Only accept the very objects exported by the generator.
  if (!inject(generatedSchemas).has(schema)) {
    throw new Error('Expected a generated contract schema');
  }
  const names = Object.keys(labels) as Name[];
  const resolved = new Map(names.map((name) => [name, resolveField(schema, controls, name)]));

  let saveBlocked = false;

  const registered = new WeakSet<AbstractControl>();

  function fields(name: Name) {
    const entry = resolved.get(name);
    if (!entry) throw new Error(`Unknown field: ${name}`);
    const { parent, field } = entry;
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
    canSubmit(): boolean {
      return names.flatMap(fields).every((field) => !field.check(true));
    },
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
    blur(name: Name, index?: number): void {
      const field = fields(name).find((entry) => entry.index === index);
      if (field) {
        show(field, false);
      }
    },
    save(send: () => void, { recheckMissing = true } = {}): void {
      const invalid = names.flatMap(fields).filter((field) => show(field, true));
      saveBlocked = recheckMissing && invalid.length > 0;
      if (invalid.length) {
        const { name, index } = invalid[0];
        focus(name, index);
        return;
      }
      send();
    },
  };
}
