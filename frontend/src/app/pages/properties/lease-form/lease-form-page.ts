import { CustomerField } from '../../../lease-fields/customer-field';
import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, ValueChangeEvent } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { addDays, addMonths, subDays } from 'date-fns';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { filter, startWith, switchMap } from 'rxjs';
import type { RentCycle, Room, RoomRent } from '../../../api/generated/client/model';
import { PreviewRentPeriodsQueryParams } from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import {
  calendarDate,
  formatDate,
  formatMoney,
  pickerDate,
  typedPickerDate,
} from '../../../core/format';
import { cycles } from '../../../core/room-rent';
import { pageNames } from '../../../core/shared-text';
import { DepositFields } from '../../../lease-fields/deposit-fields';
import { DepositFieldsModel, taipeiToday } from '../../../lease-fields/deposit-fields-model';
import { DateInput } from '../../../templates/date-input/date-input';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';
import { LeaseRoom } from './lease-room';
import { RentPreviewState } from './rent-preview';
import { RentPreviewPanel } from './rent-preview-panel';

const labels = { startDate: '起租日', endDate: '到期日', cycle: '繳法', monthlyRent: '月租金' };

@Component({
  selector: 'app-lease-form-page',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzFormModule,
    NzGridModule,
    NzInputModule,
    NzRadioModule,
    DateInput,
    DepositFields,
    CustomerField,
    FieldErrors,
    FormFields,
    FormPage,
    FormSection,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    Panel,
    RentPreviewPanel,
  ],
  templateUrl: './lease-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LeaseFormPage {
  private readonly route = inject(ActivatedRoute);
  readonly source = new LeaseRoom();
  readonly pageNames = pageNames;
  readonly cycles = cycles;
  readonly money = formatMoney;
  readonly date = formatDate;
  readonly price = signal<RoomRent | undefined>(undefined);
  readonly submission = {
    saving: signal(false),
    outcomeUnknown: signal(false),
    formErrors: signal<string[]>([]),
    resend: () => undefined,
  };
  private readonly fb = inject(FormBuilder).nonNullable;
  readonly deposit = new DepositFieldsModel();
  private readonly customer = viewChild.required(CustomerField);
  private readonly depositFields = viewChild.required(DepositFields);
  readonly form = this.fb.group({
    startDate: '',
    endDate: '',
    cycle: this.fb.control<RentCycle>('monthly'),
    monthlyRent: 0,
    deposit: this.deposit.form,
  });
  readonly fields = this.form.controls;

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly checks = contractChecks(
    PreviewRentPeriodsQueryParams,
    this.fields,
    labels,
    () => undefined,
  );

  readonly preview = new RentPreviewState(this.form, () => this.checks.canSubmit());

  validate() {
    this.checks.save(() => undefined);
    const first = Object.keys(labels).find((name) => this.form.get(name)?.invalid);
    const depositValid = this.depositFields().validate(!first);
    this.customer().validate(!first && depositValid);
    if (first) {
      const selector = first === 'cycle' ? '[formControlName="cycle"] input' : '#' + first;
      this.host.nativeElement.querySelector<HTMLElement>(selector)?.focus();
    }
  }

  constructor() {
    if (this.route.snapshot.data['forbidden']) {
      this.source.state.set({ kind: 'forbidden' });
      return;
    }
    this.route.queryParamMap
      .pipe(
        switchMap((params) => {
          this.preview.result.set(undefined);
          return this.source.load(params).pipe(
            switchMap((room) => {
              const last = this.source.last();
              const today = taipeiToday();
              const startDate =
                last && last.endDate >= today
                  ? calendarDate(addDays(pickerDate(last.endDate)!, 1))
                  : today;
              const price = room.rents.find((r) => r.cycle === 'monthly') ?? room.rents[0];
              this.checks.reset();
              this.deposit.reset();
              this.form.reset({ startDate, cycle: price.cycle });
              return this.form.events.pipe(
                filter(
                  (event) =>
                    event instanceof ValueChangeEvent &&
                    event.source.parent === this.form &&
                    event.source !== this.deposit.form,
                ),
                startWith(null),
                switchMap(() => this.request(room)),
              );
            }),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe();
  }

  private request(room: Room) {
    const { startDate, endDate, cycle, monthlyRent } = this.fields;
    const price = room.rents.find((r) => r.cycle === cycle.value)!;
    this.price.set(price);
    const start = typedPickerDate(startDate.value);
    if (!endDate.dirty)
      endDate.setValue(start ? calendarDate(subDays(addMonths(start, 12), 1)) : '', {
        onlySelf: true,
      });
    if (!monthlyRent.dirty) monthlyRent.setValue(price.monthlyRent, { emitEvent: false });
    this.deposit.updateDefaults(monthlyRent.value, startDate.value);
    for (const field of Object.values(this.fields)) {
      if (field.hasError('server')) field.updateValueAndValidity({ onlySelf: true });
    }
    return this.preview.request(room);
  }
}
