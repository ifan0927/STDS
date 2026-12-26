import { inject } from '@angular/core';
import { Routes } from '@angular/router';
import { catchError, map, of } from 'rxjs';

import { pageNames } from './core/shared-text';
import { requireAction, requireLogin } from './core/auth-guard';
import { CurrentUser } from './core/current-user';
import { Shell } from './templates/shell/shell';
import { shotRoutes } from './shot-routes';

// Where each address leads. The backend decides the actions (on /me); the
// guards only keep the screens consistent, the backend checks every request.
//
//   address           allowed with           logged out  not allowed
//   /login            anyone (calls no API)  -           -
//   /pending          a session              /login      -
//   /parties          leasing.party.list     /login      403
//   /parties/new      leasing.party.create   /login      403
//   /parties/:id/edit leasing.party.view     /login      403
//   /properties/:id/edit leasing.property.view /login   403
//   /properties/new   leasing.property.create /login    403
//   /properties       leasing.property.list  /login      403
//   /workbench        leasing.room.list      /login      403
//   /workbench/rooms/:id/edit leasing.room.view /login     403
//   /workbench/rooms/new leasing.room.create /login      403
//   /facilities       leasing.facility.list  /login      /
//   /facilities/new   leasing.facility.create /login     /
//   /users            platform.user.list     /login      /
//   /users/new        platform.user.create   /login      /
//   /users/:id/edit   platform.user.view     /login      /
//   /                 picks the first screen: /users with platform.user.list,
//                     then /facilities with leasing.facility.list,
//                     then /parties with leasing.party.list,
//                     then /properties with leasing.property.list,
//                     otherwise /pending; /login when logged out
//
// The edit page opens read-only when the person's row lacks the update
// action; 指派角色 is a dialog on /users, not an address of its own.
// Sending a person to / cannot loop: home checks the same action as each
// list's guard, and /pending needs only a session.

const peopleList = 'platform.user.list';
const facilityList = 'leasing.facility.list';

const propertyList = 'leasing.property.list';
const roomList = 'leasing.room.list';
const partyList = 'leasing.party.list';
function partyForm(path: string, name: string, action: string): Routes {
  const route = {
    path,
    title: `${name} | STDS`,
    loadComponent: () =>
      import('./pages/parties/party-form/party-form-page').then((m) => m.PartyFormPage),
  };
  return [
    { ...route, canMatch: [requireAction(action, 'tryNextRoute')] },
    { ...route, data: { forbidden: true } },
  ];
}

function propertyForm(path: string, name: string, action: string): Routes {
  const route = {
    path,
    title: `${name} | STDS`,
    loadComponent: () =>
      import('./pages/properties/property-form/property-form-page').then((m) => m.PropertyFormPage),
  };
  return [
    { ...route, canMatch: [requireAction(action, 'tryNextRoute')] },
    { ...route, data: { forbidden: true } },
  ];
}

const home = () => {
  const user = inject(CurrentUser);
  return user.load().pipe(
    map(() => {
      if (user.can(peopleList)) return '/users';
      if (user.can(facilityList)) return '/facilities';
      if (user.can(partyList)) return '/parties';
      if (user.can(propertyList)) return '/properties';
      return '/pending';
    }),
    catchError(() => of('/login')),
  );
};

const roomForm = () =>
  import('./pages/properties/room-form/room-form-page').then((m) => m.RoomFormPage);
// The workbench also lists properties; the permission matrix gives both list
// actions to the same roles.
const workbench = () =>
  import('./pages/properties/property-workbench/property-workbench-page').then(
    (m) => m.PropertyWorkbenchPage,
  );

// 新增人員 and 編輯人員 are one page.
const userForm = () => import('./pages/users/user-form/user-form-page').then((m) => m.UserFormPage);

// Pages load on first visit (loadComponent), so each new screen adds to
// its own file instead of to what every visitor downloads up front.
export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: home },
  {
    path: 'login',
    title: `${pageNames.login} | STDS`,
    loadComponent: () => import('./pages/login/login-page').then((m) => m.LoginPage),
  },
  {
    path: 'pending',
    title: `${pageNames.pending} | STDS`,
    canActivate: [requireLogin],
    loadComponent: () => import('./pages/pending/pending-page').then((m) => m.PendingPage),
  },
  {
    // Every screen after login sits inside the shell and names the action
    // it needs; the shell itself has no guard.
    path: '',
    component: Shell,
    children: [
      ...shotRoutes,
      ...partyForm('parties/new', pageNames.createParty, 'leasing.party.create'),
      ...partyForm('parties/:id/edit', pageNames.editParty, 'leasing.party.view'),
      {
        path: 'parties',
        title: `${pageNames.parties} | STDS`,
        canMatch: [requireAction(partyList, 'tryNextRoute')],
        loadComponent: () =>
          import('./pages/parties/party-list/party-list-page').then((m) => m.PartyListPage),
      },
      {
        path: 'parties',
        title: `${pageNames.parties} | STDS`,
        loadComponent: () =>
          import('./pages/parties/party-list/party-list-page').then((m) => m.PartyListPage),
        data: { forbidden: true },
      },
      ...propertyForm('properties/new', pageNames.createProperty, 'leasing.property.create'),
      ...propertyForm('properties/:id/edit', pageNames.editProperty, 'leasing.property.view'),
      {
        path: 'properties',
        title: `${pageNames.properties} | STDS`,
        canMatch: [requireAction(propertyList, 'tryNextRoute')],
        loadComponent: () =>
          import('./pages/properties/property-list/property-list-page').then(
            (m) => m.PropertyListPage,
          ),
      },
      {
        path: 'properties',
        title: `${pageNames.properties} | STDS`,
        loadComponent: () =>
          import('./pages/properties/property-list/property-list-page').then(
            (m) => m.PropertyListPage,
          ),
        data: { forbidden: true },
      },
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
        loadComponent: workbench,
      },
      {
        path: 'workbench',
        title: `${pageNames.workbench} | STDS`,
        loadComponent: workbench,
        data: { forbidden: true },
      },
      {
        path: 'facilities/new',
        title: `${pageNames.createFacility} | STDS`,
        canActivate: [requireAction('leasing.facility.create')],
        loadComponent: () =>
          import('./pages/facilities/facility-create/facility-create-page').then(
            (m) => m.FacilityCreatePage,
          ),
      },
      {
        path: 'facilities',
        title: `${pageNames.facilities} | STDS`,
        canActivate: [requireAction(facilityList)],
        loadComponent: () =>
          import('./pages/facilities/facility-list/facility-list-page').then(
            (m) => m.FacilityListPage,
          ),
      },
      {
        path: 'users',
        title: `${pageNames.users} | STDS`,
        canActivate: [requireAction(peopleList)],
        loadComponent: () =>
          import('./pages/users/user-list/user-list-page').then((m) => m.UserListPage),
      },
      {
        path: 'users/new',
        title: `${pageNames.createUser} | STDS`,
        canActivate: [requireAction('platform.user.create')],
        loadComponent: userForm,
      },
      {
        path: 'users/:id/edit',
        title: `${pageNames.editUser} | STDS`,
        canActivate: [requireAction('platform.user.view')],
        loadComponent: userForm,
      },
    ],
  },
  // An address no route knows (an old bookmark, a typo): wherever / would send
  // the person. Not redirectTo '': that redirect is relative, so the router
  // does not apply /'s own redirect after it, and the person lands on the
  // bare shell with no guard run.
  { path: '**', redirectTo: home },
];
