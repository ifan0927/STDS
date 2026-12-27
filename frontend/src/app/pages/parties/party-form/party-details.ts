import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl } from '@angular/forms';
import type { Party } from '../../../api/generated/client/model';
import { calendarDate, pickerDate } from '../../../core/format';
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

  constructor() {
    const { birthDate } = this.controls;
    this.birthday.valueChanges.pipe(takeUntilDestroyed()).subscribe((date) => {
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
