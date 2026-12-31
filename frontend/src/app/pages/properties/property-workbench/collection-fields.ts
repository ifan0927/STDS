import { Component, input } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzRadioModule } from 'ng-zorro-antd/radio';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';
import { formatMoney } from '../../../core/format';
import { Collection, dueStatus } from '../../../lease-fields/collection';
import { CollectionAmountField } from '../../../lease-fields/collection-amount';
import { ListColumn, ListColumns } from '../../../templates/list/list-columns';
import { ListTable } from '../../../templates/list/list-table';
import { PanelTable } from '../../../templates/panel-table/panel-table';

@Component({
  selector: 'app-collection-fields',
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
    ListColumn,
    ListColumns,
    ListTable,
    PanelTable,
  ],
  templateUrl: './collection-fields.html',
})
export class CollectionFields {
  readonly draft = input.required<Collection>();
  readonly disabled = input(false);
  readonly attempted = input(false);
  readonly money = formatMoney;
  readonly status = dueStatus;
}
