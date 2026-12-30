import { ChangeDetectionStrategy, Component, input, viewChild } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { TenantLookup } from './tenant-lookup';
import type { Party } from '../api/generated/client/model';
import { FormControl, ReactiveFormsModule, ValidationErrors } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import type { NewLease } from '../api/generated/client/model';
import { setEditable } from '../core/form-submission';
import { IdentityInput } from '../party-fields/identity-input';
import { PartyFields } from '../party-fields/party-fields';
import { PartyFieldsModel } from '../party-fields/party-fields-model';
import { FormSection } from '../templates/form-page/form-page-frame';
import { CustomerField } from './customer-field';

export class TenantModel {
  readonly source = new FormControl<'new' | 'existing'>('new', { nonNullable: true });
  readonly current = toSignal(this.source.valueChanges, { initialValue: this.source.value });
  readonly party = new PartyFieldsModel(new IdentityInput(true));
  readonly lookup = new TenantLookup(this.party);
  readonly tenantId = CustomerField.createControl();
  private previousErrors: ValidationErrors | null = null;

  constructor() {
    this.source.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => this.sync());
  }

  reset() {
    this.previousErrors = null;
    const identity = this.party.identity;
    identity.type.reset(identity.options.person[0].value);
    this.party.phones.clear();
    this.party.phones.push(this.party.phones.createRow());
    this.source.reset();
  }

  private sync() {
    const existing = this.source.value === 'existing';
    setEditable(this.party.form, this.source.enabled && !existing);
    if (this.party.form.enabled)
      this.party.details.togglePersonFields(this.party.form.controls.category.value);
    // Switching sources should neither reload the selection nor lose its errors.
    if (!existing && this.tenantId.enabled) {
      this.previousErrors = this.tenantId.errors;
      this.tenantId.disable();
    } else if (existing && this.source.disabled) {
      this.tenantId.disable();
    } else if (existing && this.tenantId.disabled) {
      // A pending lookup can finish while this side is hidden.
      const errors = this.tenantId.errors ?? this.previousErrors;
      this.tenantId.enable();
      if (errors) this.tenantId.setErrors(errors);
      this.previousErrors = null;
    }
  }
}

@Component({
  selector: 'app-tenant-fields',
  imports: [
    ReactiveFormsModule,
    NzFormModule,
    NzButtonModule,
    NzRadioModule,
    FormSection,
    CustomerField,
    PartyFields,
  ],
  template: `
    <app-form-section>房客</app-form-section>
    <nz-form-item>
      <nz-form-label nzRequired>房客來源</nz-form-label>
      <nz-form-control>
        <nz-radio-group [formControl]="model().source" aria-label="房客來源">
          <span nz-radio nzValue="new">新客戶</span>
          <span nz-radio nzValue="existing">既有客戶</span>
        </nz-radio-group>
      </nz-form-control>
    </nz-form-item>
    @let fresh = model().current() === 'new';
    @let match = model().lookup.match();
    <ng-template #hint>
      @if (match) {
        此證號已是客戶 {{ match.name }}，<button
          type="button"
          nz-button
          nzType="link"
          nzSize="small"
          [disabled]="model().source.disabled"
          (click)="choose(match)"
        >
          選用此客戶
        </button>
      }
    </ng-template>
    <app-party-fields
      [hidden]="!fresh"
      [model]="model().party"
      [requireContact]="true"
      [identityHint]="match ? hint : undefined"
      (identityBlur)="model().lookup.lookup()"
    />
    @if (!fresh || model().tenantId.value || match) {
      <app-customer-field
        [hidden]="fresh"
        [control]="model().tenantId"
        [missingOnSave]="missingOnSave()"
      />
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TenantFields {
  readonly model = input.required<TenantModel>();
  readonly missingOnSave = input(false);
  private readonly customer = viewChild(CustomerField);
  private readonly party = viewChild.required(PartyFields);

  protected choose(party: Party) {
    this.model().source.setValue('existing');
    this.customer()!.choose(party);
  }

  validate(focus: boolean): Pick<NewLease, 'tenantId' | 'newTenant'> | undefined {
    if (this.model().source.value === 'existing') {
      if (this.customer()?.validate(focus)) return { tenantId: this.model().tenantId.value! };
      return;
    }
    let result;
    this.party().save((newTenant) => (result = { newTenant }), focus);
    return result;
  }
}
