import { Component, inject } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { NEVER, of, throwError } from 'rxjs';

import { PartyListPage } from '../../src/app/pages/parties/party-list/party-list-page';
import { PartyWalkthrough } from '../../src/app/pages/parties/party-list/party-list.walkthrough';

function shotSource() {
  const state = inject(ActivatedRoute).snapshot.paramMap.get('state');
  return {
    listParties() {
      if (state === 'loading') return NEVER;
      if (state === 'error') return throwError(() => new Error('Unavailable'));
      return of({ items: [], total: 0, page: 1, pageSize: 20 });
    },
  };
}

@Component({
  imports: [PartyListPage],
  providers: [{ provide: PartyWalkthrough, useFactory: shotSource }],
  template: '<app-party-list-page />',
})
export class PartyListHost {}
