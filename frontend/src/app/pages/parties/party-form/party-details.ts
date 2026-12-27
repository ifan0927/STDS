import { signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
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

  readonly rejectedBirthday = signal('');

  // The picker restores its last selection on blur for both empty and disabled dates.
  typeBirthday(event: Event) {
    if (!(event.target instanceof HTMLInputElement)) return;
    const date = typedPickerDate(event.target.value);
    if (date === null) this.birthday.setValue(null);
    this.rejectedBirthday.set(date && afterToday(date) ? calendarDate(date) : '');
  }

  constructor() {
    const { birthDate } = this.controls;
    this.birthday.valueChanges.pipe(takeUntilDestroyed()).subscribe((date) => {
      this.rejectedBirthday.set('');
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
