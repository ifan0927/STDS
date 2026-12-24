import { Component, inject, input } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { NEVER, of, throwError } from 'rxjs';

import { PropertyListPage } from '../../src/app/pages/properties/property-list/property-list-page';
import { PropertyWalkthrough } from '../../src/app/pages/properties/property-list/property-list.walkthrough';

function shotSource() {
  const state = inject(ActivatedRoute).snapshot.paramMap.get('state');
  return {
    listProperties() {
      if (state === 'loading') return NEVER;
      if (state === 'error') return throwError(() => new Error('Unavailable'));
      return of({ items: [], total: 0, page: 1, pageSize: 20 });
    },
  };
}

@Component({
  imports: [PropertyListPage],
  providers: [{ provide: PropertyWalkthrough, useFactory: shotSource }],
  template: '<app-property-list-page [status]="status()" />',
})
export class PropertyListHost {
  readonly status = input<string>();
}
