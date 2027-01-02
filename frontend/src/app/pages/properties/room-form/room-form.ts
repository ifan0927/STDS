import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  OnInit,
  output,
  signal,
  computed,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { NzCheckboxModule } from 'ng-zorro-antd/checkbox';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { FieldErrors } from '../../../templates/field-errors/field-errors';
import { ActionButton } from '../../../templates/action-button/action-button';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { LeasingService } from '../../../api/generated/client';
import type { Room } from '../../../api/generated/client/model';
import { NewRoom } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { rentPayload, RentValue } from '../../../core/room-rent';
import { pageNames } from '../../../core/shared-text';
import { AreaInput } from '../../../templates/area-input/area-input';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { RentInput } from '../../../templates/rent-input/rent-input';
import { roomTypes } from '../room-labels';

import { distinctUntilChanged, tap } from 'rxjs';
import { roomTitle } from '../property-workbench/workbench-items';

const remove = 'leasing.room.delete';
function deletion(name: string) {
  return {
    question: `確定要刪除 ${name} 嗎？`,
    consequence: '刪除後無法復原。',
    verb: '刪除',
    success: `已刪除 ${name}`,
  } as const;
}

const labels = {
  propertyId: pageNames.properties,
  number: '房號',
  type: '房型',
  hasMeter: '電表',
  floor: '樓層',
  areaHundredths: '坪數',
  rents: '繳法與租金',
  facilityIds: '設備',
  note: '備註',
};
const description = '房間可能已新增。請以相同內容重新送出，或回到工作台確認。';

@Component({
  selector: 'app-room-form',
  providers: [ConfirmDialog],
  imports: [
    FieldErrors,
    ActionButton,
    NzModalModule,
    AreaInput,
    NzCheckboxModule,
    FormsModule,
    ReactiveFormsModule,
    NzFormModule,
    NzGridModule,
    NzInputModule,
    NzSelectModule,
    FormFields,
    FormPage,
    FormSection,
    RentInput,
  ],
  templateUrl: './room-form.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomForm implements OnInit {
  readonly room = input<Room>();
  private readonly id = computed(() => this.room()?.id);
  readonly facilities = input.required<{ value: string; label: string }[]>();
  protected readonly noteMax = 2000;
  readonly properties = input.required<{ value: string; label: string }[]>();
  readonly initial = input.required<string | null>();
  readonly canSave = input.required<boolean>();
  readonly listLink = input.required<string>();
  readonly deleted = output();
  private readonly dialog = inject(ConfirmDialog);
  private readonly deleting = signal(false);
  protected readonly reason = computed(
    () => this.room()?.blockedActions.find((item) => item.action === remove)?.reason,
  );
  protected readonly canDelete = computed(() => this.room()?.allowedActions.includes(remove));
  readonly saved = output<Room>();
  protected readonly labels = labels;
  protected readonly types = Object.entries(roomTypes).map(([value, label]) => ({ value, label }));
  protected readonly serverErrors = serverErrors;
  private readonly api = inject(LeasingService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly rent = viewChild.required(RentInput);
  protected readonly form = new FormGroup({
    propertyId: new FormControl<string | null>(null),
    number: new FormControl('', { nonNullable: true }),
    type: new FormControl<NewRoom['type'] | null>(null),
    hasMeter: new FormControl(true, { nonNullable: true }),
    floor: new FormControl('', { nonNullable: true }),
    areaHundredths: new FormControl<number | null>(null),
    note: new FormControl('', { nonNullable: true }),
    rents: new FormControl<RentValue[]>([], { nonNullable: true }),
    facilityIds: new FormControl<string[]>([], { nonNullable: true }),
  });
  protected readonly checks = contractChecks(NewRoom, this.form.controls, labels, (name) => {
    // Local checks have already focused the first invalid area or rent input.
    const afterArea = ['rents', 'facilityIds', 'note'].includes(name);
    if (afterArea && this.form.controls.areaHundredths.hasError('area')) {
      return;
    }
    if (afterArea && this.form.controls.rents.hasError('rents')) return;
    const selector = name === 'rents' ? 'app-rent-input input' : '#' + name;
    this.host.nativeElement.querySelector<HTMLInputElement>(selector)?.focus();
  });
  private readonly creation = new IdempotentSubmission(
    { name: pageNames.createRoom, listName: pageNames.workbench, list: '/workbench' },
    (body: NewRoom, key: string) => this.api.createRoom(body, { 'Idempotency-Key': key }),
  );
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: computed(() => this.canSave() && !this.deleting()),
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  protected readonly busy = computed(() => this.deleting() || this.submission.saving());
  protected readonly formState = {
    saving: this.busy,
    formErrors: this.submission.formErrors,
    outcomeUnknown: this.submission.outcomeUnknown,
    resend: this.submission.resend.bind(this.submission),
  };
  protected readonly recovery = { description, saved: (room: Room) => this.saved.emit(room) };

  constructor() {
    const { type, hasMeter } = this.form.controls;
    type.valueChanges.pipe(distinctUntilChanged(), takeUntilDestroyed()).subscribe((value) => {
      if (!this.room() && hasMeter.pristine)
        hasMeter.setValue(value !== 'parking', { onlySelf: true });
    });
  }

  protected setNoMeter(checked: boolean) {
    const { hasMeter } = this.form.controls;
    hasMeter.markAsDirty();
    hasMeter.setValue(!checked);
  }

  ngOnInit() {
    const room = this.room();
    if (!room) {
      this.form.controls.propertyId.reset(this.initial());
      return;
    }
    const { propertyId, number, type, floor, areaHundredths, note, rents, facilities } = room;
    this.form.reset({
      propertyId,
      number,
      type,
      hasMeter: room.hasMeter,
      floor,
      areaHundredths: areaHundredths ?? null,
      note,
      rents: rentPayload(rents),
      facilityIds: facilities.map(({ id }) => id),
    });
  }

  protected confirmDelete() {
    const room = this.room();
    if (!room || !this.canDelete() || this.reason() || this.busy()) return;
    this.dialog.open({
      ...deletion(roomTitle(room)),
      destructive: true,
      request: () => {
        this.deleting.set(true);
        setEditable(this.form, false);
        return this.api.deleteRoom(room.id).pipe(tap({ error: () => this.deleting.set(false) }));
      },
      done: () => this.deleted.emit(),
    });
  }

  protected save() {
    if (this.deleting()) return;
    // Check rents first so earlier fields can take focus on the same save.
    const rentsValid = this.rent().checkForSave();
    const area = this.form.controls.areaHundredths;
    if (area.hasError('area')) {
      area.markAsTouched();
      this.host.nativeElement.querySelector<HTMLInputElement>('#areaHundredths')?.focus();
    }
    this.checks.save(() => {
      if (!rentsValid || area.hasError('area')) return;
      const {
        propertyId,
        number,
        type,
        hasMeter,
        rents,
        facilityIds,
        floor,
        areaHundredths,
        note,
      } = this.form.getRawValue();
      if (propertyId === null || type === null) return;
      const id = this.id();
      const body = {
        number,
        type,
        hasMeter,
        rents,
        facilityIds,
        ...(floor && { floor }),
        ...(areaHundredths !== null && { areaHundredths }),
        ...(note && { note }),
      };
      this.submission.send(
        () =>
          id === undefined
            ? this.creation.submit({ propertyId, ...body })
            : this.api.updateRoom(id, body),
        this.recovery.saved,
      );
    });
  }
}
