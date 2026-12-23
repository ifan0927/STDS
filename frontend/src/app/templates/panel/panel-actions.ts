import { Directive, inject, TemplateRef } from '@angular/core';

/**
 * Marks a panel's own actions, shown at the right of its title:
 *
 *   <app-panel title="基本資料">
 *     <ng-container *appPanelActions>
 *       <a nz-button nzType="link" nzSize="small" routerLink="edit">{{ common.edit }}</a>
 *     </ng-container>
 *     ...
 *   </app-panel>
 *
 * Only on a panel with a title. Small link buttons, at most two; the
 * page's main action stays in the page frame.
 */
@Directive({ selector: '[appPanelActions]' })
export class PanelActions {
  readonly template = inject<TemplateRef<void>>(TemplateRef);
}
