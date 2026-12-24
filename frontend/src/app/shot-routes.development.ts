import type { Routes } from '@angular/router';

import { requireAction } from './core/auth-guard';

export const shotRoutes: Routes = [
  {
    path: 'ui-shots/parties/:state',
    canActivate: [requireAction('leasing.party.list')],
    loadComponent: () => import('../../e2e/ui-shots/party-list-host').then((m) => m.PartyListHost),
  },
  {
    path: 'ui-shots/panel-table/:state',
    canActivate: [requireAction('platform.user.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/panel-table-host').then((m) => m.PanelTableHost),
  },
];
