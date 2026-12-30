import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzFlexModule } from 'ng-zorro-antd/flex';

import type { RentPreview } from '../../../api/generated/client/model';
import { formatDate, formatMoney } from '../../../core/format';
import { common } from '../../../core/shared-text';

@Component({
  selector: 'app-rent-preview-panel',
  imports: [NzAlertModule, NzFlexModule],
  templateUrl: './rent-preview-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RentPreviewPanel {
  readonly result = input.required<RentPreview | undefined>();
  readonly loading = input.required<boolean>();
  readonly failure = input.required<string>();
  readonly common = common;
  readonly money = formatMoney;
  readonly date = formatDate;
}
