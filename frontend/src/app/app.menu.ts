import { Me, Role } from './api/generated/client/model';

/** One entry in the menu on the left of every screen after login. */
export interface MenuEntry {
  /** Where the entry leads. */
  readonly path: string;
  readonly label: string;
  /** An ng-zorro icon; app.config.ts must register it. */
  readonly icon: string;
  /**
   * The action the backend must allow (CurrentUser.can) for the entry to
   * show: the same action as the route's guard in app.routes.ts, so the
   * menu never offers a screen that would turn the person away.
   */
  readonly action: string;
}

/** The menu, in the order it shows. The shell shows the entries the backend allows. */
export const menu: readonly MenuEntry[] = [
  { path: '/users', label: '人員管理', icon: 'team', action: 'platform.user.list' },
];

// Walkthrough only. Replace with the list action from /me after the contract lands.
export const facilities = { path: '/facilities', label: '設施清單' };

export function canListFacilities(me: Me | null): boolean {
  return !!me?.roles.some((role) => role === Role.admin || role === Role.leasing_staff);
}
