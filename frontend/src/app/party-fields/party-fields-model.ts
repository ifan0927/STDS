import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup } from '@angular/forms';
import type { Party } from '../api/generated/client/model';
import type { NewParty } from '../api/generated/zod/stdsApi.schemas.zod';
import { RowList } from '../core/row-list';
import { PartyDetails } from './party-details';
import { IdentityInput } from './identity-input';

export class PartyFieldsModel {
  readonly phones = new RowList(() => new FormControl('', { nonNullable: true }), true);

  readonly details = new PartyDetails();
  readonly form;
  constructor(readonly identity = new IdentityInput()) {
    this.form = new FormGroup({
      identityType: identity.type,
      identityNumber: identity.number,
      category: new FormControl<NewParty['category']>('person', { nonNullable: true }),
      name: new FormControl('', { nonNullable: true }),
      phones: this.phones,
      ...this.details.controls,
    });
    this.form.controls.category.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => {
      if (this.form.controls.category.enabled)
        this.details.togglePersonFields(this.form.controls.category.value);
    });
    this.phones.push(this.phones.createRow());
    this.identity.init(this.form.controls.category);
  }

  load(party: Party) {
    const { name, category, phones } = party;
    this.phones.clear();
    for (const number of phones.length ? phones : ['']) {
      this.phones.push(new FormControl(number, { nonNullable: true }));
    }
    this.form.reset({
      name,
      category,
      phones: this.phones.getRawValue(),
      birthDate: party.birthDate ?? '',
      registeredAddress: party.registeredAddress ?? '',
      occupation: party.occupation ?? '',
      emergencyContact: party.emergencyContact ?? '',
    });
    this.identity.type.reset(party.identityType ?? '');
  }

  fields(): NewParty {
    const { category, name } = this.form.getRawValue();
    return {
      category,
      name,
      ...this.identity.fields(),
      phones: this.phones.requestValues(),
      ...this.details.fields(),
    };
  }
}
