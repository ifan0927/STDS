import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  viewChild,
} from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { afterToday } from '../core/format';
import { DateInput } from '../templates/date-input/date-input';
import { FieldErrors } from '../templates/field-errors/field-errors';
import { FormSection } from '../templates/form-page/form-page-frame';
import { DepositFieldsModel } from './deposit-fields-model';

const latest = { exceeded: afterToday, message: '收款日期不可晚於今天' };

@Component({
  selector: 'app-deposit-fields',
  imports: [
    ReactiveFormsModule,
    NzFormModule,
    NzGridModule,
    NzInputModule,
    NzRadioModule,
    DateInput,
    FieldErrors,
    FormSection,
  ],
  templateUrl: './deposit-fields.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DepositFields {
  readonly model = input.required<DepositFieldsModel>();
  readonly latest = latest;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly date = viewChild(DateInput);

  validate(focus: boolean) {
    const error = this.model().validate();
    const late = this.date()?.check() === false;
    const name = error ?? (late ? 'deposit.receipt.receivedDate' : undefined);
    if (focus && name) {
      const selector =
        name === 'deposit.receipt.method' ? '#receiptMethod input' : '[id="' + name + '"]';
      this.host.nativeElement.querySelector<HTMLElement>(selector)?.focus();
    }
    return !name;
  }
}
