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
import { pairwise } from 'rxjs';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CurrentUser } from '../../../core/current-user';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { serverErrors } from '../../../core/problem';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { FormFields, FormPage, FormSection } from '../../../templates/form-page/form-page-frame';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { RecordSelect } from '../../../templates/record-select/record-select';
import {
  limits,
  NewProperty,
  PropertyWalkthrough,
  walkthroughChecks,
} from './property-walkthrough';

const labels = {
  name: '名稱',
  shortName: '簡稱',
  address: '地址',
  landlordId: '房東',
  contactId: '聯絡人',
  facilityNote: '設施備註',
  note: '備註',
};
const recoveryText = '物業可能已新增。請以相同內容重新送出，或回到清單確認。';

@Component({
  selector: 'app-property-form-page',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    NzFormModule,
    NzInputModule,
    FormFields,
    FormPage,
    FormSection,
    PageBody,
    PageFrame,
    RecordSelect,
  ],
  providers: [PropertyWalkthrough],
  templateUrl: './property-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyFormPage {
  protected readonly pageNames = pageNames;
  protected readonly labels = labels;
  protected readonly notes = ['facilityNote', 'note'] as const;
  protected readonly nameMax = limits.name;
  protected readonly shortNameMax = limits.shortName;
  protected readonly addressMax = limits.address;
  protected readonly noteMax = limits.note;
  protected readonly serverErrors = serverErrors;
  private readonly api = inject(PropertyWalkthrough);
  protected readonly search = this.api.search;
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  protected readonly user = inject(CurrentUser);
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  protected readonly canSave = computed(
    () => !this.forbidden && this.user.can('leasing.party.list'),
  );

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true }),
    shortName: new FormControl('', { nonNullable: true }),
    address: new FormControl('', { nonNullable: true }),
    landlordId: new FormControl<string | null>(null),
    contactId: new FormControl<string | null>(null),
    facilityNote: new FormControl('', { nonNullable: true }),
    note: new FormControl('', { nonNullable: true }),
  });
  private readonly landlord = viewChild.required<RecordSelect>('landlord');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly checks = walkthroughChecks(this.form.controls, labels, (name) => {
    if (name === 'landlordId') this.landlord().focus();
    else this.host.nativeElement.querySelector<HTMLElement>('#' + name)?.focus();
  });
  private readonly creation = new IdempotentSubmission((body: NewProperty, key: string) =>
    this.api.create(body, key),
  );
  protected readonly submission = new FormSubmission({
    record: signal(undefined),
    form: this.form,
    canSave: this.canSave,
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  protected readonly recovery = { description: recoveryText, saved: () => this.saved() };

  constructor() {
    const { landlordId, contactId } = this.form.controls;
    landlordId.valueChanges.pipe(pairwise(), takeUntilDestroyed()).subscribe(([previous, next]) => {
      if (previous !== null && previous !== next && contactId.value === previous) {
        contactId.reset();
      }
    });
  }

  protected save() {
    this.checks.save(() => {
      const { landlordId, contactId, ...details } = this.form.getRawValue();
      if (landlordId === null) return;
      const body = { ...details, landlordId, ...(contactId === null ? {} : { contactId }) };
      this.submission.send(
        () => this.creation.submit(body),
        () => this.saved(),
      );
    });
  }

  private saved() {
    this.message.success(savedMessage);
    void this.router.navigate(['/properties'], { queryParamsHandling: 'preserve' });
  }
}
