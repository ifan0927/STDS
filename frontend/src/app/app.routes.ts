import { inject } from '@angular/core';
import { Router, Routes } from '@angular/router';
import { catchError, map, of } from 'rxjs';

import { canListFacilities } from './app.menu';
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
//   /facilities       walkthrough roles      /login      /
//   /users            platform.user.list     /login      /
//   /users/new        platform.user.create   /login      /
//   /users/:id/edit   platform.user.view     /login      /
//   /                 picks the first screen: /users with platform.user.list,
//                     otherwise /pending; /login when logged out
//
// The edit page opens read-only when the person's row lacks the update
// action; 指派角色 is a dialog on /users, not an address of its own.
// Sending a person to / cannot loop: / picks /users only with the action
// /users needs (peopleList), and /pending needs only a session.

const peopleList = 'platform.user.list';

// The first screen after login: the people list when the backend allows it,
// otherwise 待開通. Without a session, the login page.
const home = () => {
  const user = inject(CurrentUser);
  return user.load().pipe(
    map(() => (user.can(peopleList) ? '/users' : '/pending')),
    catchError(() => of('/login')),
  );
};

// 新增人員 and 編輯人員 are one page.
const userForm = () => import('./pages/users/user-form/user-form-page').then((m) => m.UserFormPage);

// Pages load on first visit (loadComponent), so each new screen adds to
// its own file instead of to what every visitor downloads up front.
export const routes: Routes = [
  { path: '', pathMatch: 'full', redirectTo: home },
  {
    path: 'login',
    title: '登入 | STDS',
    loadComponent: () => import('./pages/login/login-page').then((m) => m.LoginPage),
  },
  {
    path: 'pending',
    title: '帳號待開通 | STDS',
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
      {
        path: 'facilities',
        title: '設施清單 | STDS',
        // Walkthrough only. Replace the role guard with requireAction after the contract lands.
        canActivate: [
          () => {
            const router = inject(Router);
            return inject(CurrentUser)
              .load()
              .pipe(
                map((me) => canListFacilities(me) || router.parseUrl('/')),
                catchError(() => of(router.parseUrl('/login'))),
              );
          },
        ],
        loadComponent: () =>
          import('./pages/facilities/facility-list/facility-list-page').then(
            (m) => m.FacilityListPage,
          ),
      },
      {
        path: 'users',
        title: '人員管理 | STDS',
        canActivate: [requireAction(peopleList)],
        loadComponent: () =>
          import('./pages/users/user-list/user-list-page').then((m) => m.UserListPage),
      },
      {
        path: 'users/new',
        title: '新增人員 | STDS',
        canActivate: [requireAction('platform.user.create')],
        loadComponent: userForm,
      },
      {
        path: 'users/:id/edit',
        title: '編輯人員 | STDS',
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
