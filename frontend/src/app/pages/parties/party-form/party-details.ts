import { signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import type { NzDatePickerComponent } from 'ng-zorro-antd/date-picker';
import { FormControl } from '@angular/forms';
import type { Party } from '../../../api/generated/client/model';
import { afterToday, calendarDate, pickerDate, typedPickerDate } from '../../../core/format';
import { setEditable } from '../../../core/form-submission';

export class PartyDetails {
  readonly controls = {
    birthDate: new FormControl('', { nonNullable: true }),
    occupation: new FormControl('', { nonNullable: true }),
    registeredAddress: new FormControl('', { nonNullable: true }),
    emergencyContact: new FormControl('', { nonNullable: true }),
  };
  // The picker uses Date, while contract checks and requests use calendar strings.
  readonly birthday = new FormControl<Date | null>(null);

  readonly futureBirthday = signal(false);

  // The picker only recognizes its display format and may revert the input on blur.
  // Keep the latest text in the request control so save never uses an older date.
  typeBirthday(event: Event) {
    if (!(event.target instanceof HTMLInputElement)) return;
    const text = event.target.value;
    const date = typedPickerDate(text);
    const normalized = date ? calendarDate(date) : text;
    const { birthDate } = this.controls;
    birthDate.markAsDirty();
    birthDate.setValue(normalized);
    this.futureBirthday.set(false);
    if (date !== undefined && normalized === text) {
      this.birthday.setValue(date, { emitEvent: false });
    }
  }

  checkBirthday(picker?: NzDatePickerComponent) {
    const { birthDate } = this.controls;
    const date = typedPickerDate(birthDate.value);
    const future = birthDate.enabled && !!date && afterToday(date);
    this.futureBirthday.set(future);
    if (picker) {
      if (date === undefined) picker.inputValue = birthDate.value;
      else this.birthday.setValue(date, { emitEvent: false });
    }
    return !future;
  }

  constructor() {
    const { birthDate } = this.controls;
    this.birthday.valueChanges.pipe(takeUntilDestroyed()).subscribe((date) => {
      this.futureBirthday.set(false);
      birthDate.markAsDirty();
      birthDate.setValue(date ? calendarDate(date) : '');
    });
  }

  initBirthday(value?: string) {
    this.birthday.reset(pickerDate(value), { emitEvent: false });
  }

  togglePersonFields(category: Party['category']) {
    const { birthDate, occupation, registeredAddress } = this.controls;
    for (const field of [birthDate, occupation, registeredAddress]) {
      setEditable(field, category === 'person');
    }
  }

  fields() {
    const { birthDate, occupation, registeredAddress, emergencyContact } = this.controls;
    return {
      ...(birthDate.enabled && birthDate.value && { birthDate: birthDate.value }),
      ...(occupation.enabled && occupation.value && { occupation: occupation.value }),
      ...(registeredAddress.enabled &&
        registeredAddress.value && {
          registeredAddress: registeredAddress.value,
        }),
      ...(emergencyContact.value && { emergencyContact: emergencyContact.value }),
    };
  }
}
