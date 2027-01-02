import { Routes } from '@angular/router';

import { guardPanel } from '../../templates/panel-form/panel-submission';
import { requireAction } from '../../core/auth-guard';
import { pageNames } from '../../core/shared-text';

const roomList = 'leasing.room.list';
const roomForm = () => import('./room-form/room-form-page').then((m) => m.RoomFormPage);
// The workbench also lists properties; the permission matrix gives both list
// actions to the same roles.
const workbench = () =>
  import('./property-workbench/property-workbench-page').then((m) => m.PropertyWorkbenchPage);

const lease = {
  path: 'workbench/leases/new',
  title: `${pageNames.createLease} | STDS`,
  loadComponent: () => import('./lease-form/lease-form-page').then((m) => m.LeaseFormPage),
};

const renewal = {
  path: 'workbench/leases/:id/renew',
  title: `${pageNames.renewLease} | STDS`,
  loadComponent: () => import('./renewal/renewal-page').then((m) => m.RenewalPage),
};

const adjustRent = {
  path: 'workbench/leases/:id/adjust-rent',
  title: `${pageNames.adjustRent} | STDS`,
  loadComponent: () => import('./adjust-rent/adjust-rent-page').then((m) => m.AdjustRentPage),
};

export const workbenchRoutes: Routes = [
  {
    ...adjustRent,
    canMatch: [requireAction('leasing.lease.adjust_rent', 'tryNextRoute')],
    canDeactivate: [(page, _route, _state, next) => page.canLeave(next.url)],
  },
  { ...adjustRent, data: { forbidden: true } },
  {
    ...renewal,
    canMatch: [requireAction('leasing.lease.renew', 'tryNextRoute')],
    canDeactivate: [(page, _route, _state, next) => page.canLeave(next.url)],
  },
  { ...renewal, data: { forbidden: true } },
  { ...lease, canMatch: [requireAction('leasing.lease.create', 'tryNextRoute')] },
  { ...lease, data: { forbidden: true } },
  {
    path: 'workbench/rooms/new',
    title: `${pageNames.createRoom} | STDS`,
    canMatch: [requireAction('leasing.room.create', 'tryNextRoute')],
    loadComponent: roomForm,
  },
  {
    path: 'workbench/rooms/new',
    title: `${pageNames.createRoom} | STDS`,
    loadComponent: roomForm,
    data: { forbidden: true },
  },
  {
    path: 'workbench/rooms/:id/edit',
    title: `${pageNames.editRoom} | STDS`,
    canMatch: [requireAction('leasing.room.view', 'tryNextRoute')],
    loadComponent: roomForm,
  },
  {
    path: 'workbench/rooms/:id/edit',
    title: `${pageNames.editRoom} | STDS`,
    loadComponent: roomForm,
    data: { forbidden: true },
  },
  {
    path: 'workbench',
    title: `${pageNames.workbench} | STDS`,
    canMatch: [requireAction(roomList, 'tryNextRoute')],
    canDeactivate: [guardPanel],
    runGuardsAndResolvers: 'always',
    loadComponent: workbench,
  },
  {
    path: 'workbench',
    title: `${pageNames.workbench} | STDS`,
    loadComponent: workbench,
    data: { forbidden: true },
  },
];
