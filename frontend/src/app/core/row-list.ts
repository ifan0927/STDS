import { FormArray, FormControl } from '@angular/forms';

/** One control per visible row. Only the request omits blank rows. */
export class RowList<T> extends FormArray<FormControl<T>> {
  private sent?: FormControl<T>[];

  constructor(
    readonly createRow: () => FormControl<T>,
    private readonly skipBlank = false,
  ) {
    super([]);
  }

  skips(value: unknown): boolean {
    return this.skipBlank && (value == null || (typeof value === 'string' && !value.trim()));
  }

  /** Call when building the request. A resend reuses the same body and row identities. */
  requestValues(): T[] {
    this.sent = this.controls.filter((row) => !this.skips(row.value));
    return this.sent.map((row) => row.value);
  }

  submittedRow(index: number): FormControl<T> | undefined {
    const row = (this.sent ?? this.controls)[index];
    return row && this.controls.includes(row) ? row : undefined;
  }
}
