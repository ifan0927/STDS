import { FormControl } from '@angular/forms';
import type { Party } from '../../../api/generated/client/model';
import { setEditable } from '../../../core/form-submission';

export class PartyDetails {
  readonly controls = {
    birthDate: new FormControl('', { nonNullable: true }),
    occupation: new FormControl('', { nonNullable: true }),
    registeredAddress: new FormControl('', { nonNullable: true }),
    emergencyContact: new FormControl('', { nonNullable: true }),
  };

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
