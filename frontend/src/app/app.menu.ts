import { pageNames } from './core/shared-text';

const groups = {
  leasing: { label: '租賃', icon: 'home' },
} as const;

type GroupKey = keyof typeof groups;

/** One entry in the menu on the left of every screen after login. */
interface MenuLink {
  /** Where the entry leads. */
  readonly path: string;
  readonly queryParams?: Record<string, string>;
  readonly label: string;
  /**
   * The action the backend must allow (CurrentUser.can) for the entry to
   * show: the same action as the route's guard in app.routes.ts, so the
   * menu never offers a screen that would turn the person away.
   */
  readonly action: string;
}

// Only top-level links need their own icon. Register icons in app.config.ts.
type TopLevelLink = MenuLink & { readonly icon: string; readonly group?: never };
export type MenuEntry = TopLevelLink | (MenuLink & { readonly group: GroupKey });

/** The menu, in the order it shows. The shell shows the entries the backend allows. */
export const menu: readonly MenuEntry[] = [
  { path: '/users', label: pageNames.users, icon: 'team', action: 'platform.user.list' },
  { path: '/parties', label: pageNames.parties, icon: 'user', action: 'leasing.party.list' },
  {
    path: '/workbench',
    queryParams: { view: 'due' },
    label: pageNames.workbench,
    group: 'leasing',
    action: 'leasing.room.list',
  },
  {
    path: '/properties',
    label: pageNames.properties,
    group: 'leasing',
    action: 'leasing.property.list',
  },
  {
    path: '/facilities',
    label: pageNames.facilities,
    group: 'leasing',
    action: 'leasing.facility.list',
  },
];

interface MenuGroup {
  readonly label: string;
  readonly icon: string;
  readonly children: MenuEntry[];
}

/** Keep each group at its first visible entry. */
export function groupMenu(entries: readonly MenuEntry[]): (TopLevelLink | MenuGroup)[] {
  const result: (TopLevelLink | MenuGroup)[] = [];
  const visibleGroups = new Map<GroupKey, MenuGroup>();
  for (const entry of entries) {
    if (!entry.group) {
      result.push(entry);
      continue;
    }

    let group = visibleGroups.get(entry.group);
    if (!group) {
      group = { ...groups[entry.group], children: [] };
      visibleGroups.set(entry.group, group);
      result.push(group);
    }
    group.children.push(entry);
  }
  return result;
}
