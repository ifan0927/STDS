import { Component, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';

import { formatDate, formatMoney } from '../../src/app/core/format';
import { FormSubmission, setEditable } from '../../src/app/core/form-submission';
import { FormFields, FormPage } from '../../src/app/templates/form-page/form-page-frame';
import { Grid } from '../../src/app/templates/grid/grid';
import { GridItem } from '../../src/app/templates/grid/grid-item';
import { PageBody } from '../../src/app/templates/page-frame/page-body';
import { PageFrame } from '../../src/app/templates/page-frame/page-frame';
import { Panel } from '../../src/app/templates/panel/panel';

@Component({
  imports: [
    PageFrame,
    PageBody,
    Grid,
    GridItem,
    FormPage,
    FormFields,
    Panel,
    ReactiveFormsModule,
    NzFormModule,
    NzInputModule,
    NzFlexModule,
  ],
  template: `
    <app-page-frame title="費用試算" width="formWithResult">
      <app-grid *appPageBody>
        <app-grid-item [span]="16">
          <app-form-page
            [form]="form"
            [submission]="submission"
            [canSave]="true"
            [recovery]="null"
            listLink="/"
          >
            <ng-container *appFormFields>
              <nz-form-item>
                <nz-form-label nzFor="date">日期</nz-form-label>
                <nz-form-control
                  ><input nz-input id="date" formControlName="date"
                /></nz-form-control>
              </nz-form-item>
              <nz-form-item>
                <nz-form-label nzFor="amount">未稅金額</nz-form-label>
                <nz-form-control
                  ><input nz-input id="amount" formControlName="amount"
                /></nz-form-control>
              </nz-form-item>
              <nz-form-item>
                <nz-form-label nzFor="tax">稅額</nz-form-label>
                <nz-form-control><input nz-input id="tax" formControlName="tax" /></nz-form-control>
              </nz-form-item>
            </ng-container>
          </app-form-page>
        </app-grid-item>
        <app-grid-item [span]="8">
          <app-panel title="含稅金額">
            <div nz-flex nzJustify="space-between">
              <span>{{ date }}</span>
              <span>{{ total }}</span>
            </div>
          </app-panel>
        </app-grid-item>
      </app-grid>
    </app-page-frame>
  `,
})
export class FormWithResultHost {
  protected readonly form = new FormGroup({
    date: new FormControl('2026-12-27', { nonNullable: true }),
    amount: new FormControl(38500, { nonNullable: true }),
    tax: new FormControl(1925, { nonNullable: true }),
  });
  protected readonly date = formatDate(this.form.controls.date.value);
  protected readonly total = formatMoney(
    this.form.controls.amount.value + this.form.controls.tax.value,
  );
  protected readonly submission = new FormSubmission({
    record: signal(undefined),
    form: this.form,
    canSave: signal(true),
    applyEditable: (editable) => setEditable(this.form, editable),
  });
}
