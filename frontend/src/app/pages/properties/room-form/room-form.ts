import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  OnInit,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzSelectModule } from 'ng-zorro-antd/select';
import { Room } from '../../../api/generated/zod/stdsApi.schemas.zod';
import { contractChecks } from '../../../core/contract-checks';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { RentValue } from '../../../core/room-rent';
import { pageNames } from '../../../core/shared-text';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { RentInput } from '../../../templates/rent-input/rent-input';
import { roomTypes } from '../room-labels';
import { RoomDraft, WalkthroughRooms } from '../walkthrough-rooms';

const labels = { propertyId: pageNames.properties, number: '房號', type: '房型' };
const description = '房間可能已新增。請以相同內容重新送出，或回到工作台確認。';

@Component({
  selector: 'app-room-form',
  imports: [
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
  readonly properties = input.required<{ value: string; label: string }[]>();
  readonly initial = input.required<string | null>();
  readonly canSave = input.required<boolean>();
  readonly listLink = input.required<string>();
  readonly saved = output<Room>();
  protected readonly labels = labels;
  protected readonly types = Object.entries(roomTypes).map(([value, label]) => ({ value, label }));
  protected readonly serverErrors = serverErrors;
  private readonly rooms = inject(WalkthroughRooms);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly rent = viewChild.required(RentInput);
  protected readonly form = new FormGroup({
    propertyId: new FormControl<string | null>(null),
    number: new FormControl('', { nonNullable: true }),
    type: new FormControl<Room['type'] | null>(null),
    rents: new FormControl<RentValue[]>([], { nonNullable: true }),
  });
  // Until the create schema exists, check the three shared fields on the generated room.
  protected readonly checks = contractChecks<Pick<typeof Room.shape, keyof typeof labels>>(
    Room,
    this.form.controls,
    labels,
    (name) => this.host.nativeElement.querySelector<HTMLInputElement>('#' + name)?.focus(),
  );
  private readonly creation = new IdempotentSubmission((body: RoomDraft, key: string) => {
    const property = this.properties().find((option) => option.value === body.propertyId)!;
    return this.rooms.create(body, key, property.label);
  });
  protected readonly submission = new FormSubmission({
    record: signal(undefined),
    form: this.form,
    canSave: this.canSave,
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  protected readonly recovery = { description, saved: (room: Room) => this.saved.emit(room) };

  ngOnInit() {
    this.form.controls.propertyId.reset(this.initial());
  }

  protected save() {
    this.checks.save(() => {
      if (!this.rent().checkForSave()) return;
      const { propertyId, number, type, rents } = this.form.getRawValue();
      if (propertyId === null || type === null) return;
      this.submission.send(
        () => this.creation.submit({ propertyId, number, type, rents }),
        this.recovery.saved,
      );
    });
  }
}
