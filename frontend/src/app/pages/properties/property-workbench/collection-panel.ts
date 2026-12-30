import {
  Component,
  ElementRef,
  computed,
  inject,
  input,
  linkedSignal,
  output,
  signal,
} from '@angular/core';
import { FormGroup, FormsModule } from '@angular/forms';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { EMPTY, noop } from 'rxjs';
import { formatMoney } from '../../../core/format';
import { Collection, dueStatus } from '../../../lease-fields/collection';
import { CollectionAmountField } from '../../../lease-fields/collection-amount';
import { FormFields } from '../../../templates/form-page/form-page-frame';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelForm } from '../../../templates/panel-form/panel-form';
import { PanelSubmission } from '../../../templates/panel-form/panel-submission';
import { PanelTable } from '../../../templates/panel-table/panel-table';
import { Example, Walkthrough } from './walkthrough';
import { rowId } from './workbench-items';

@Component({
  selector: 'app-collection-panel',
  imports: [
    FormsModule,
    NzButtonModule,
    NzFlexModule,
    NzFormModule,
    NzInputModule,
    NzRadioModule,
    NzTableModule,
    NzTagModule,
    CollectionAmountField,
    FormFields,
    ListColumn,
    ListColumns,
    ListTable,
    PanelForm,
    PanelTable,
  ],
  templateUrl: './collection-panel.html',
})
export class CollectionPanel {
  readonly entry = input.required<Example>();
  readonly filter = input.required<string>();
  readonly queue = input.required<Example[]>();
  readonly nextRoom = output<string>();
  private readonly demo = inject(Walkthrough);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly money = formatMoney;
  readonly status = dueStatus;
  readonly key = computed(() => [this.entry().detail.id, this.filter()].join('/'));
  readonly draft = computed(() => {
    this.key();
    this.demo.revision();
    return new Collection(this.entry().charges);
  });
  readonly notice = linkedSignal({
    source: () => [this.key(), this.demo.revision()],
    computation: () => 0,
  });
  readonly next = computed(() => {
    const first = this.queue().find((e) => e !== this.entry());
    return (
      first && {
        id: rowId(first.row),
        text: first.row.room.number + ' ' + first.row.lease?.tenantName,
      }
    );
  });
  readonly panel = new PanelSubmission({
    record: this.key,
    form: new FormGroup({}),
    canSave: signal(true),
    applyEditable: noop,
    saved: noop,
    reload: () => EMPTY,
    idempotent: { forget: noop, resend: () => EMPTY, outcomeUnknown: signal(false) },
  });

  save() {
    const form = this.draft();
    const error = form.submit();
    if (error) {
      this.host.nativeElement.querySelector<HTMLElement>('#' + error)?.focus();
      return;
    }
    this.demo.collect(this.entry(), form);
    this.notice.set(form.total);
  }
}
