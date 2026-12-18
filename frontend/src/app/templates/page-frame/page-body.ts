import { Directive, inject, TemplateRef } from '@angular/core';

/**
 * Marks a page's body inside app-page-frame:
 * `<ng-container *appPageBody> ... </ng-container>`. As a template, the
 * body is created only when the frame shows it, so nothing in it runs (no
 * binding, no request of a child component) while the page is loading,
 * not found or not permitted.
 */
@Directive({ selector: '[appPageBody]' })
export class PageBody {
  readonly template = inject(TemplateRef);
}
