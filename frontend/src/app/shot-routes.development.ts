import type { Routes } from '@angular/router';

import { requireAction } from './core/auth-guard';

export const shotRoutes: Routes = [
  {
    path: 'ui-shots/properties/:state',
    canActivate: [requireAction('leasing.party.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/property-list-host').then((m) => m.PropertyListHost),
  },
  {
    path: 'ui-shots/panel-table/:state',
    canActivate: [requireAction('platform.user.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/panel-table-host').then((m) => m.PanelTableHost),
  },
];
