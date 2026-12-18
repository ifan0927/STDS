import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * The actions of one table row, side by side on one line. Each action is a
 * small link button, so links and buttons look the same:
 *
 *   <app-row-actions>
 *     <a nz-button nzType="link" nzSize="small" [routerLink]="...">編輯</a>
 *     <button nz-button nzType="link" nzSize="small" nzDanger type="button" (click)="...">停用</button>
 *   </app-row-actions>
 */
@Component({
  selector: 'app-row-actions',
  template: '<ng-content />',
  styleUrl: './row-actions.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RowActions {}
