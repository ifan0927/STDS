import type { Routes } from '@angular/router';

import { requireAction } from './core/auth-guard';

export const shotRoutes: Routes = [
  {
    path: 'ui-shots/form-with-result',
    canActivate: [requireAction('platform.user.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/form-with-result-host').then((m) => m.FormWithResultHost),
  },
  {
    path: 'ui-shots/panel-table/:state',
    canActivate: [requireAction('platform.user.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/panel-table-host').then((m) => m.PanelTableHost),
  },
  {
    path: 'ui-shots/selectable-list',
    canActivate: [requireAction('platform.user.list')],
    loadComponent: () =>
      import('../../e2e/ui-shots/selectable-list-host').then((m) => m.SelectableListHost),
  },
];
