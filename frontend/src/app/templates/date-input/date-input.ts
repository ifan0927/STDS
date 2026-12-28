import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  DestroyRef,
  inject,
  input,
  model,
  OnInit,
  TemplateRef,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { AbstractControl, FormControl, NgModel, ReactiveFormsModule } from '@angular/forms';
import { NzDatePickerComponent, NzDatePickerModule } from 'ng-zorro-antd/date-picker';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { calendarDate, typedPickerDate } from '../../core/format';

@Component({
  selector: 'app-date-input',
  imports: [ReactiveFormsModule, NzDatePickerModule, NzFormModule, NzInputModule],
  templateUrl: './date-input.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DateInput implements OnInit {
  readonly requiredMark = input(false);
  readonly fieldId = input.required<string>();
  readonly label = input.required<string>();
  readonly control = input.required<FormControl<string>>();
  readonly errorTip = input.required<
    string | TemplateRef<{ $implicit: AbstractControl | NgModel }>
  >();
  readonly latest = input<{ exceeded: (date: Date) => boolean; message: string }>();

  // The picker uses Date, while contract checks and requests use calendar strings.
  readonly pickerControl = new FormControl<Date | null>(null);

  readonly tooLate = model(false);
  private lastText = '';

  // Remember local writes before valueChanges fires so typing never resets the picker.
  private writeText(text: string) {
    const control = this.control();
    this.lastText = text;
    control.markAsDirty();
    control.setValue(text);
  }

  // The picker only recognizes its display format and may revert the input on blur.
  // Keep the latest text in the request control so save never uses an older date.
  typeDate(event: Event) {
    if (!(event.target instanceof HTMLInputElement)) return;
    const text = event.target.value;
    const date = typedPickerDate(text);
    const normalized = date ? calendarDate(date) : text;
    this.writeText(normalized);
    this.tooLate.set(false);
    if (date !== undefined && normalized === text) {
      this.pickerControl.setValue(date, { emitEvent: false });
    }
  }

  check(picker?: NzDatePickerComponent) {
    const control = this.control();
    const date = typedPickerDate(control.value);
    const late = control.enabled && !!date && this.afterLatest(date);
    this.tooLate.set(late);
    if (picker) {
      if (date === undefined) picker.inputValue = control.value;
      else this.pickerControl.setValue(date, { emitEvent: false });
    }
    return !late;
  }

  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);
  protected readonly afterLatest = (date: Date) => this.latest()?.exceeded(date) ?? false;

  ngOnInit() {
    const control = this.control();
    control.statusChanges
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.changeDetector.markForCheck());
    this.lastText = control.value;
    this.pickerControl.reset(typedPickerDate(control.value) ?? null, { emitEvent: false });
    control.valueChanges.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((text) => {
      if (text !== control.value || text === this.lastText) return;
      this.lastText = text;
      this.pickerControl.setValue(typedPickerDate(text) ?? null, { emitEvent: false });
      this.tooLate.set(false);
    });
    this.pickerControl.valueChanges.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((date) => {
      this.tooLate.set(false);
      this.writeText(date ? calendarDate(date) : '');
    });
  }
}
