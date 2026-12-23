import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * The actions of one table row, side by side on one line. Each action is a
 * small default button, so links and buttons look the same:
 *
 *   <app-row-actions>
 *     <a nz-button nzSize="small" [routerLink]="...">{{ common.edit }}</a>
 *     <button nz-button nzSize="small" nzDanger type="button" (click)="...">{{ common.deactivate }}</button>
 *   </app-row-actions>
 */
@Component({
  selector: 'app-row-actions',
  template: '<ng-content />',
  styleUrl: './row-actions.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RowActions {}
