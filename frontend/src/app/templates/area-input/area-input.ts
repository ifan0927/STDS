import { ChangeDetectionStrategy, Component, computed, signal } from '@angular/core';
import { ControlValueAccessor, NG_VALIDATORS, NG_VALUE_ACCESSOR, Validator } from '@angular/forms';
import { NzInputModule } from 'ng-zorro-antd/input';
import { checkArea } from '../../core/room-area';

@Component({
  selector: 'app-area-input',
  imports: [NzInputModule],
  providers: [
    { provide: NG_VALUE_ACCESSOR, useExisting: AreaInput, multi: true },
    { provide: NG_VALIDATORS, useExisting: AreaInput, multi: true },
  ],
  template: `
    <input
      nz-input
      #field
      id="areaHundredths"
      inputmode="decimal"
      [value]="raw()"
      [disabled]="disabled()"
      (input)="edit(field.value)"
      (blur)="touch()"
    />
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AreaInput implements ControlValueAccessor, Validator {
  protected readonly raw = signal('');
  protected readonly disabled = signal(false);
  private readonly area = computed(() => checkArea(this.raw()));
  private change: (value: number | null) => void = () => undefined;
  protected touch: () => void = () => undefined;

  writeValue(value: number | null): void {
    this.raw.set(value == null ? '' : String(value / 100));
  }

  registerOnChange(change: (value: number | null) => void): void {
    this.change = change;
  }

  registerOnTouched(touch: () => void): void {
    this.touch = touch;
  }

  setDisabledState(disabled: boolean): void {
    this.disabled.set(disabled);
  }

  protected edit(text: string): void {
    this.raw.set(text);
    this.change(this.area().value);
  }

  validate() {
    const { error } = this.area();
    return error ? { area: error } : null;
  }
}
