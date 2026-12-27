import { Component, computed, input } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';

import {
  userStatusColors,
  userStatusLabels,
} from '../../src/app/pages/users/user-list/user-status-labels';
import { ListColumn, ListColumns } from '../../src/app/templates/list/list-columns';
import { ListTable } from '../../src/app/templates/list/list-table';
import { RowActions } from '../../src/app/templates/list/row-actions';
import { PageBody } from '../../src/app/templates/page-frame/page-body';
import { PageFrame } from '../../src/app/templates/page-frame/page-frame';
import { Panel } from '../../src/app/templates/panel/panel';
import { PanelActions } from '../../src/app/templates/panel/panel-actions';
import { PanelTable } from '../../src/app/templates/panel-table/panel-table';
import { people } from './fixtures';

// A static example for screenshots until a real page uses the template.
@Component({
  imports: [
    PageFrame,
    PageBody,
    Panel,
    PanelActions,
    PanelTable,
    ListColumn,
    ListColumns,
    ListTable,
    RowActions,
    NzButtonModule,
    NzTableModule,
    NzTagModule,
  ],
  template: `
    <app-page-frame title="板橋服務中心">
      <ng-container *appPageBody>
        <app-panel title="人員">
          <button *appPanelActions type="button" nz-button nzType="link" nzSize="small">
            新增人員
          </button>
          <app-panel-table
            [rows]="rows()"
            [loading]="state() === 'loading'"
            [error]="error()"
            emptyText="尚無人員"
          >
            <ng-container *appListTable>
              <thead>
                <tr appListColumns>
                  <th appColumn="name" nzEllipsis>名稱</th>
                  <th appColumn="freeText" nzEllipsis>Email</th>
                  <th appColumn="number" nzAlign="right">角色數</th>
                  <th appColumn="status">狀態</th>
                  <th appColumn="threeActions">操作</th>
                </tr>
              </thead>
              <tbody>
                @for (user of rows(); track user.id) {
                  <tr>
                    <td nzEllipsis [title]="user.displayName">{{ user.displayName }}</td>
                    <td nzEllipsis [title]="user.email">{{ user.email }}</td>
                    <td nzAlign="right">{{ user.roles.length }}</td>
                    <td>
                      <nz-tag [nzColor]="colors[user.status]">{{ labels[user.status] }}</nz-tag>
                    </td>
                    <td>
                      <app-row-actions>
                        <button nz-button nzSize="small" type="button">編輯</button>
                        @if (user.allowedActions.includes('platform.user.assign_roles')) {
                          <button nz-button nzSize="small" type="button">指派</button>
                        }
                        @if (user.allowedActions.includes('platform.user.deactivate')) {
                          <button nz-button nzSize="small" nzDanger type="button">停用</button>
                        }
                      </app-row-actions>
                    </td>
                  </tr>
                }
              </tbody>
            </ng-container>
          </app-panel-table>
        </app-panel>
      </ng-container>
    </app-page-frame>
  `,
})
export class PanelTableHost {
  readonly state = input.required<string>();
  protected readonly rows = computed(() => {
    const state = this.state();
    if (state === 'ready') return people;
    if (state !== 'twelve' && state !== 'long') return [];

    return Array.from({ length: state === 'long' ? 240 : 12 }, (_, index) => ({
      ...people[index % people.length],
      id: String(index + 1),
      email: `staff${index + 1}@example.com`,
    }));
  });
  protected readonly error = computed(() => (this.state() === 'error' ? new Error() : undefined));
  protected readonly colors = userStatusColors;
  protected readonly labels = userStatusLabels;
}
