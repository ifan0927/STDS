import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { addDays, addMonths, subDays } from 'date-fns';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { catchError, EMPTY, startWith, switchMap, timer } from 'rxjs';
import type { RentCycle, RentPreview, RoomRent } from '../../../api/generated/client/model';
import { PreviewRentPeriodsQueryParams } from '../../../api/generated/zod/leasing/leasing.zod';
import { contractChecks } from '../../../core/contract-checks';
import {
  calendarDate,
  formatDate,
  formatDateTime,
  formatMoney,
  pickerDate,
  typedPickerDate,
} from '../../../core/format';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import { cycles } from '../../../core/room-rent';
import { common, pageNames } from '../../../core/shared-text';
import { DateInput } from '../../../templates/date-input/date-input';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { Grid } from '../../../templates/grid/grid';
import { GridItem } from '../../../templates/grid/grid-item';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { Panel } from '../../../templates/panel/panel';
import { LeaseSource, RoomData } from './lease.walkthrough';

const labels = { startDate: '起租日', endDate: '到期日', cycle: '繳法', monthlyRent: '月租金' };

function blocked(id: string, room?: RoomData) {
  if (!id) return '請先從工作台選擇房間';
  if (!room) return '找不到此房間';
  if (room.status === 'inactive') return '此房間已停用，不能新增租約';
  if (room.ended) return '此物業已結束代管，不能新增租約';
  return room.rents.length ? '' : '此房間尚無繳法定價，請先編輯房間';
}

@Component({
  selector: 'app-lease-form-page',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzAlertModule,
    NzFlexModule,
    NzFormModule,
    NzGridModule,
    NzInputModule,
    NzRadioModule,
    DateInput,
    FieldErrors,
    FormFields,
    FormPage,
    FormSection,
    Grid,
    GridItem,
    PageBody,
    PageFrame,
    Panel,
  ],
  templateUrl: './lease-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LeaseFormPage {
  private readonly route = inject(ActivatedRoute);
  private readonly source = inject(LeaseSource);
  readonly forbidden = this.route.snapshot.data['forbidden'] === true;
  readonly pageNames = pageNames;
  readonly common = common;
  readonly cycles = cycles;
  readonly money = formatMoney;
  readonly date = formatDate;
  readonly room = signal<RoomData | undefined>(undefined);
  readonly reason = signal('');
  readonly price = signal<RoomRent | undefined>(undefined);
  readonly last = signal<RoomData['leases'][number] | undefined>(undefined);
  readonly result = signal<RentPreview | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');
  readonly submission = {
    saving: signal(false),
    outcomeUnknown: signal(false),
    formErrors: signal<string[]>([]),
    resend: () => undefined,
  };
  private readonly fb = inject(FormBuilder).nonNullable;
  readonly form = this.fb.group({
    startDate: '',
    endDate: '',
    cycle: this.fb.control<RentCycle>('monthly'),
    monthlyRent: 0,
  });
  readonly fields = this.form.controls;

  private readonly checks = contractChecks(
    PreviewRentPeriodsQueryParams,
    this.fields,
    labels,
    () => undefined,
  );

  constructor() {
    if (this.forbidden) return;
    this.route.queryParamMap
      .pipe(
        switchMap((params) => {
          const id = params.get('room') ?? '';
          this.room.set(undefined);
          this.result.set(undefined);
          return this.source.room(id).pipe(
            switchMap((room) => {
              this.room.set(room);
              this.reason.set(blocked(id, room));
              if (!room || this.reason()) return EMPTY;
              const last = room.leases.find((lease) => !lease.hasNext);
              this.last.set(last);
              const startDate = last
                ? calendarDate(addDays(pickerDate(last.endDate)!, 1))
                : formatDateTime(new Date().toISOString()).slice(0, 10);
              const price = room.rents.find((r) => r.cycle === 'monthly') ?? room.rents[0];
              this.checks.reset();
              this.form.reset({ startDate, cycle: price.cycle });
              return this.form.valueChanges.pipe(
                startWith(null),
                switchMap(() => this.request(room)),
              );
            }),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe((result) => {
        this.result.set(result);
        this.loading.set(false);
      });
  }

  private request(room: RoomData) {
    const { startDate, endDate, cycle, monthlyRent } = this.fields;
    const price = room.rents.find((r) => r.cycle === cycle.value)!;
    this.price.set(price);
    const start = typedPickerDate(startDate.value);
    if (!endDate.dirty)
      endDate.setValue(start ? calendarDate(subDays(addMonths(start, 12), 1)) : '', {
        onlySelf: true,
      });
    if (!monthlyRent.dirty) monthlyRent.setValue(price.monthlyRent, { emitEvent: false });
    for (const field of Object.values(this.fields)) {
      if (field.hasError('server')) field.updateValueAndValidity({ onlySelf: true });
    }
    this.failure.set('');
    this.loading.set(false);
    this.checks.save(() => this.loading.set(true));
    if (!this.loading()) {
      this.result.set(undefined);
      return EMPTY;
    }
    const params = this.form.getRawValue();
    return timer(300).pipe(
      switchMap(() => this.source.preview(room.id, params)),
      catchError((error) => {
        const problem = readProblem(error);
        showProblemOnForm(this.form, problem);
        this.failure.set(problem.message);
        this.loading.set(false);
        this.result.set(undefined);
        return EMPTY;
      }),
    );
  }
}
