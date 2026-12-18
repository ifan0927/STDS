import { inject } from '@angular/core';
import { Routes } from '@angular/router';
import { catchError, map, of } from 'rxjs';

import { authGuard } from './core/auth-guard';
import { CurrentUser } from './core/current-user';
import { Shell } from './layout/shell/shell';

// The first screen after login: the people list when the backend allows it,
// otherwise 待開通. Without a session, the login page.
const home = () => {
  const user = inject(CurrentUser);
  return user.load().pipe(
    map(() => (user.can('platform.user.list') ? '/users' : '/pending')),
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
    loadComponent: () => import('./pages/pending/pending-page').then((m) => m.PendingPage),
  },
  {
    // Every screen after login sits inside the shell, behind authGuard.
    path: '',
    component: Shell,
    canActivate: [authGuard],
    children: [
      {
        path: 'users',
        title: '人員管理 | STDS',
        loadComponent: () =>
          import('./pages/users/user-list/user-list-page').then((m) => m.UserListPage),
      },
      {
        path: 'users/new',
        title: '新增人員 | STDS',
        loadComponent: userForm,
      },
      {
        path: 'users/:id/edit',
        title: '編輯人員 | STDS',
        loadComponent: userForm,
      },
      {
        path: 'users/:id/roles',
        title: '指派角色 | STDS',
        loadComponent: () =>
          import('./pages/users/user-roles/user-roles-page').then((m) => m.UserRolesPage),
      },
    ],
  },
  { path: '**', redirectTo: '' },
];
