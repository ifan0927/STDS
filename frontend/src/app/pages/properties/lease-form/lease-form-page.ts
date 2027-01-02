import { TenantFields, TenantModel } from '../../../lease-fields/tenant-fields';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, ValueChangeEvent } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { addDays } from 'date-fns';
import { defaultExpiry } from '../lease-expiry';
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
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { leaseSave } from './lease-save';
import { LeaseRoom, noPrices } from './lease-room';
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
    TenantFields,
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
  private readonly fb = inject(FormBuilder).nonNullable;
  readonly deposit = new DepositFieldsModel();
  readonly tenant = new TenantModel();
  private readonly tenantFields = viewChild.required(TenantFields);
  private readonly depositFields = viewChild.required(DepositFields);
  readonly form = this.fb.group({
    startDate: '',
    endDate: '',
    cycle: this.fb.control<RentCycle>('monthly'),
    monthlyRent: 0,
    deposit: this.deposit.form,
    tenantId: this.tenant.tenantId,
    newTenant: this.tenant.party.form,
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

  private refreshed?: Room;
  protected readonly save = leaseSave(
    (room) => (this.refreshed = room),
    () => this.tenant.lookup.lookup(true),
  );
  readonly recovery = this.save.recovery;
  readonly submission = new FormSubmission({
    record: computed(() => this.source.room()?.id),
    canSave: computed(() => !!this.source.room() && !this.source.reason()),
    form: this.form,
    idempotent: this.save.creation,
    applyEditable: (editable) => {
      if (!editable) setEditable(this.tenant.source, false);
      const { startDate, endDate, cycle, monthlyRent, deposit } = this.fields;
      for (const control of [startDate, endDate, cycle, monthlyRent, deposit])
        setEditable(control, editable);
      // Enabling this last restores the conditional receipt controls.
      setEditable(this.deposit.received, editable);
      if (editable) setEditable(this.tenant.source, true);

      if (editable && this.refreshed) {
        const room = this.refreshed;
        this.refreshed = undefined;
        if (room.id !== this.source.room()?.id) return;
        this.source.room.set(room);
        if (!room.rents.length) {
          this.source.reason.set(noPrices);
          return;
        }
        const cycle = this.fields.cycle;
        const selected =
          room.rents.find((r) => r.cycle === cycle.value) ??
          room.rents.find((r) => r.cycle === 'monthly') ??
          room.rents[0];
        cycle.setValue(selected.cycle);
      }
    },
  });

  validate() {
    if (this.form.disabled) return;
    this.checks.save(() => undefined);
    const first = Object.keys(labels).find((name) => this.form.get(name)?.invalid);
    const depositValid = this.depositFields().validate(!first);
    const tenant = this.tenantFields().validate(!first && depositValid);
    if (first) {
      const selector = first === 'cycle' ? '[formControlName="cycle"] input' : '#' + first;
      this.host.nativeElement.querySelector<HTMLElement>(selector)?.focus();
      return;
    }
    if (!depositValid || !tenant) return;
    const { startDate, endDate, cycle, monthlyRent, deposit } = this.form.getRawValue();
    const body = {
      startDate,
      endDate,
      cycle,
      monthlyRent,
      ...tenant,
      roomId: this.source.room()!.id,
      billingHalfMonths: this.price()!.billingHalfMonths,
      deposit: this.deposit.receipt.enabled ? deposit : { amount: deposit.amount },
    };
    this.submission.send(() => this.save.creation.submit(body), this.recovery.saved);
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
              this.tenant.reset();
              return this.form.events.pipe(
                filter(
                  (event) =>
                    event instanceof ValueChangeEvent &&
                    this.tenant.source.enabled &&
                    event.source.parent === this.form &&
                    event.source !== this.deposit.form &&
                    event.source !== this.fields.tenantId &&
                    event.source !== this.fields.newTenant,
                ),
                startWith(null),
                switchMap(() => this.request(this.source.room()!)),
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
      endDate.setValue(start ? defaultExpiry(start) : '', {
        onlySelf: true,
      });
    if (!monthlyRent.dirty) monthlyRent.setValue(price.monthlyRent, { emitEvent: false });
    this.deposit.updateDefaults(monthlyRent.value, startDate.value);
    for (const name of Object.keys(labels)) {
      const field = this.form.get(name)!;
      if (field.hasError('server')) field.updateValueAndValidity({ onlySelf: true });
    }
    return this.preview.request(room);
  }
}
