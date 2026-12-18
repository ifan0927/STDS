import {
  Directive,
  inject,
  Injector,
  input,
  OnInit,
  TemplateRef,
  ViewContainerRef,
} from '@angular/core';

/**
 * Shows a list's table (ListTable) inside the list's nz-table; only
 * app-list uses it.
 *
 * ng-zorro's table parts (thead, tbody, tr, th, td) find their nz-table by
 * dependency injection, and a template looks up dependencies where it is
 * declared (the page), not where it is shown. Created with the injector
 * from here, inside nz-table, they find it; without it the header and rows
 * would lose the table's styles, and the empty text would not show.
 */
@Directive({ selector: '[appTableContent]' })
export class TableContent implements OnInit {
  readonly template = input.required<TemplateRef<unknown>>({ alias: 'appTableContent' });

  private readonly container = inject(ViewContainerRef);
  private readonly injector = inject(Injector);

  ngOnInit(): void {
    // A page's table template stays the same while the table is shown.
    this.container.createEmbeddedView(this.template(), undefined, { injector: this.injector });
  }
}
