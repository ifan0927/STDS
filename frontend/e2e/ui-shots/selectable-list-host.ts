import { Component } from '@angular/core';
import { NzDescriptionsModule } from 'ng-zorro-antd/descriptions';

import { Grid } from '../../src/app/templates/grid/grid';
import { GridItem } from '../../src/app/templates/grid/grid-item';
import { PageBody } from '../../src/app/templates/page-frame/page-body';
import { PageFrame } from '../../src/app/templates/page-frame/page-frame';
import { Panel } from '../../src/app/templates/panel/panel';
import {
  SelectableItem,
  SelectableList,
} from '../../src/app/templates/selectable-list/selectable-list';

const items: SelectableItem[] = [
  { id: '305', text: 'F305' },
  {
    id: '306',
    text: 'F306 林美玲',
    secondary: '和安大樓 租金 $15,800',
    status: { text: '逾期 8 天', color: 'warning' },
  },
  {
    id: '307',
    text: 'F307 吳心怡',
    secondary: '和安大樓 租金 $17,250',
    status: { text: '逾期 52 天', color: 'error' },
  },
  {
    id: '308',
    text: 'F308 陳志明',
    secondary: '三和河岸生活園區第一期青年共居住宅東側別館 租金 $18,500',
    status: { text: '已生效', color: 'success' },
  },
  { id: '309', text: 'F309', status: { text: '已停用', color: 'default' } },
  { id: '310', text: 'F310 黃雅婷', secondary: '山景大樓 租金 $16,300' },
];

// Static fixture for measuring mixed rows before a page uses secondary text.
@Component({
  imports: [PageFrame, PageBody, Grid, GridItem, Panel, SelectableList, NzDescriptionsModule],
  template: `
    <app-page-frame title="租約" width="workbench">
      <ng-container *appPageBody>
        <app-grid>
          <app-grid-item [span]="8">
            <app-panel title="房間">
              <app-selectable-list
                label="房間清單"
                searchLabel="房號或承租人"
                [items]="items"
                selectedId="307"
                loadingText="正在讀取房間"
                emptyText="沒有符合條件的房間"
              />
            </app-panel>
          </app-grid-item>
          <app-grid-item [span]="16">
            <app-panel title="和安大樓 F307">
              <nz-descriptions [nzColumn]="2">
                <nz-descriptions-item nzTitle="承租人">吳心怡</nz-descriptions-item>
                <nz-descriptions-item nzTitle="月租金">$17,250</nz-descriptions-item>
              </nz-descriptions>
            </app-panel>
          </app-grid-item>
        </app-grid>
      </ng-container>
    </app-page-frame>
  `,
})
export class SelectableListHost {
  protected readonly items = items;
}
