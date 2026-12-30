import {
  Component,
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  computed,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  output,
  TemplateRef,
  runInInjectionContext,
  signal,
  viewChild,
} from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NewParty, newPartyPhonesMax } from '../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../core/contract-checks';
import { afterToday } from '../core/format';
import { DateInput } from '../templates/date-input/date-input';
import { FieldErrors } from '../templates/field-errors/field-errors';
import { FormSection } from '../templates/form-page/form-page-frame';
import { RepeatableRows } from '../templates/repeatable-rows/repeatable-rows';
import { PartyFieldsModel } from './party-fields-model';

export const labels = {
  category: '類別',
  name: '名稱',
  identityType: '證號類別',
  identityNumber: '證號',
  phones: '電話',
  birthDate: '生日',
  occupation: '職業',
  registeredAddress: '戶籍地址',
  emergencyContact: '緊急聯絡人',
};

const missing = {
  identityType: '請選擇證號類別',
  identityNumber: '請填寫證號',
  phones: '請填寫電話',
};

@Component({
  selector: 'app-party-fields',
  imports: [
    NzFlexModule,
    NzSelectModule,
    FieldErrors,
    ReactiveFormsModule,
    NzFormModule,
    NzInputModule,
    NzRadioModule,
    DateInput,
    NzGridModule,
    FormSection,
    RepeatableRows,
  ],
  templateUrl: './party-fields.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartyFields {
  readonly model = input.required<PartyFieldsModel>();
  readonly identityHint = input<TemplateRef<void>>();
  readonly identityBlur = output<void>();
  readonly prefix = input('');
  // For new parties only. Do not combine with masked or replacing.
  readonly requireContact = input(false);
  readonly readOnly = input(false);
  readonly masked = input(false);
  readonly replacing = input(false);
  protected readonly labels = labels;
  protected readonly max = newPartyPhonesMax;
  protected readonly afterToday = afterToday;
  protected readonly futureBirthday = signal(false);
  private readonly birthday = viewChild(DateInput);
  private readonly rows = viewChild(RepeatableRows);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  private readonly injector = inject(Injector);
  protected readonly checks = computed(() => {
    const controls = this.model().form.controls;
    return runInInjectionContext(this.injector, () =>
      contractChecks<Pick<typeof NewParty.shape, keyof typeof labels>>(
        NewParty,
        controls,
        labels,
        (name, index) => (this.first = { name, index }),
      ),
    );
  });

  constructor() {
    const detector = inject(ChangeDetectorRef);
    effect((cleanup) => {
      const sub = this.model().form.events.subscribe(() => detector.markForCheck());
      cleanup(() => sub.unsubscribe());
    });
  }

  private focus(name: keyof typeof labels, index?: number) {
    if (name === 'phones') {
      if (this.model().phones.length) this.rows()?.focus(index ?? 0);
      else this.host.querySelector<HTMLButtonElement>('app-repeatable-rows button')?.focus();
    } else this.host.querySelector<HTMLElement>('#' + CSS.escape(this.prefix() + name))?.focus();
  }

  private first?: { name: keyof typeof labels; index?: number };

  save(send: (details: NewParty) => void, focus = true) {
    const birthday = this.birthday();
    if (!birthday) this.futureBirthday.set(false);
    const late = birthday && !birthday.check();
    if (late && !this.requireContact()) {
      this.focus('birthDate');
      return;
    }

    const model = this.model();
    let first = this.checkFields();
    const include = (name: keyof typeof labels) => {
      const order = Object.keys(labels);
      if (!first || order.indexOf(name) < order.indexOf(first.name)) first = { name };
    };
    if (late) include('birthDate');
    if (this.requireContact()) {
      const { identityType, identityNumber, phones } = model.form.controls;
      if (!identityType.value || !identityNumber.value.trim()) {
        const required = identityType.value ? 'identityNumber' : 'identityType';
        const field = model.form.controls[required];
        field.markAsTouched();
        field.setErrors({ contract: missing[required] });
        include(required);
      }
      if (phones.controls.every((row) => phones.skips(row.value))) {
        phones.setErrors({ contract: missing.phones });
        include('phones');
      }
    }
    if (!first) send(model.fields());
    else if (focus) this.focus(first.name, first.index);
  }

  private checkFields(): typeof this.first {
    this.first = undefined;
    this.checks().save(() => undefined);
    return this.first;
  }
}
