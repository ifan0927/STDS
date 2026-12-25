import { Component } from '@angular/core';

import { PageBody } from '../../src/app/templates/page-frame/page-body';
import { PageFrame } from '../../src/app/templates/page-frame/page-frame';
import { Panel } from '../../src/app/templates/panel/panel';

@Component({
  imports: [PageFrame, PageBody, Panel],
  template: `
    <app-page-frame width="workbench" title="物業">
      <ng-container *appPageBody>
        <app-panel>板橋服務中心</app-panel>
      </ng-container>
    </app-page-frame>
  `,
})
export class WorkbenchWidthHost {}
