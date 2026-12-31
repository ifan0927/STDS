import { Component, input } from '@angular/core';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { formatMoney } from '../core/format';
import { CollectionAmount } from './collection';

@Component({
  selector: 'app-collection-amount',
  imports: [NzFormModule, NzInputModule],
  template: `
    @let field = row();
    @let message = field.touched || attempted() ? field.error : '';
    <nz-form-item>
      <nz-form-control [nzValidateStatus]="message ? 'error' : ''" [nzErrorTip]="message">
        <input
          nz-input
          [disabled]="disabled()"
          #amount
          [id]="fieldId()"
          inputmode="numeric"
          aria-label="本次收款"
          [value]="field.value"
          (input)="field.edit(amount.value)"
          (blur)="field.touched = true"
        />
      </nz-form-control>
    </nz-form-item>
    @if (checked() && field.shortfall) {
      <label
        ><input
          type="checkbox"
          [disabled]="disabled()"
          #box
          [checked]="field.settle"
          (change)="field.settle = box.checked"
        />
        以此金額結清</label
      >
      <br />尚差 {{ money(field.shortfall) }}
    }
  `,
})
export class CollectionAmountField {
  readonly disabled = input(false);
  readonly row = input.required<CollectionAmount>();
  readonly fieldId = input.required<string>();
  readonly attempted = input.required<boolean>();
  readonly checked = input.required<boolean>();
  readonly money = formatMoney;
}
