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

export const workbenchRoutes: Routes = [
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
