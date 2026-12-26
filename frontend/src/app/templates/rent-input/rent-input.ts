import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  signal,
  viewChildren,
} from '@angular/core';
import { ControlValueAccessor, NG_VALIDATORS, NG_VALUE_ACCESSOR, Validator } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { checkRents, rentRows, RentValue } from '../../core/room-rent';

/**
 * Seed the RentValue[] control with rentPayload(room.rents). Only user edits
 * normalize the control value, since writeValue must not emit changes.
 * Disable the control while saving or viewing a read-only room.
 */
@Component({
  selector: 'app-rent-input',
  imports: [NzFormModule, NzGridModule, NzInputModule, NzTypographyModule],
  providers: [
    { provide: NG_VALUE_ACCESSOR, useExisting: RentInput, multi: true },
    { provide: NG_VALIDATORS, useExisting: RentInput, multi: true },
  ],
  templateUrl: './rent-input.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RentInput implements ControlValueAccessor, Validator {
  private readonly inputs = viewChildren<ElementRef<HTMLInputElement>>('fieldInput');
  private readonly raw = signal(rentRows([]));
  protected readonly rows = computed(() => checkRents(this.raw()));
  protected readonly disabled = signal(false);
  protected readonly blocked = signal(false);
  protected readonly visited = signal(new Set<number>());
  private change: (value: RentValue[]) => void = () => undefined;
  private touch: () => void = () => undefined;

  writeValue(value: RentValue[] | null): void {
    this.raw.set(rentRows(value ?? []));
    this.blocked.set(false);
    this.visited.set(new Set());
  }

  registerOnChange(change: (value: RentValue[]) => void): void {
    this.change = change;
  }

  registerOnTouched(touch: () => void): void {
    this.touch = touch;
  }

  setDisabledState(disabled: boolean): void {
    this.disabled.set(disabled);
  }

  protected edit(index: number, key: 'rent' | 'months', text: string): void {
    this.raw.update((rows) => rows.map((row, i) => (i === index ? { ...row, [key]: text } : row)));
    this.change(this.rows().flatMap(({ value }) => value ?? []));
  }

  protected blur(index: number): void {
    const visited = new Set(this.visited()).add(index);
    const row = Math.floor(index / 2);
    if (this.rows()[row].fractional) visited.add(row * 2 + 1);
    this.visited.set(visited);
    this.touch();
  }

  private firstError(): number {
    return this.rows()
      .flatMap((row) => row.fields)
      .findIndex((field) => field.required || field.error);
  }

  validate() {
    return this.firstError() < 0 ? null : { rents: true };
  }

  /** Reveal missing values and focus the first error. Disabled controls pass as in Angular. */
  checkForSave(): boolean {
    if (this.disabled()) return true;
    const index = this.firstError();
    this.blocked.set(index >= 0);
    if (index < 0) return true;
    this.inputs()[index].nativeElement.focus();
    return false;
  }
}
