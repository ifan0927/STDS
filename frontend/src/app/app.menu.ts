/** One entry in the menu on the left of every screen after login. */
export interface MenuEntry {
  /** Where the entry leads. */
  readonly path: string;
  readonly label: string;
  /** An ng-zorro icon; app.config.ts must register it. */
  readonly icon: string;
  readonly group?: string;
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
  {
    path: '/facilities',
    label: '設施清單',
    icon: 'home',
    group: '租賃',
    action: 'leasing.facility.list',
  },
];

interface MenuGroup {
  readonly label: string;
  readonly icon: string;
  readonly children: MenuEntry[];
}

/** Keep each group at its first visible entry, using that entry's icon. */
export function groupMenu(entries: readonly MenuEntry[]): (MenuEntry | MenuGroup)[] {
  const result: (MenuEntry | MenuGroup)[] = [];
  const groups = new Map<string, MenuGroup>();
  for (const entry of entries) {
    if (!entry.group) {
      result.push(entry);
      continue;
    }

    let group = groups.get(entry.group);
    if (!group) {
      group = { label: entry.group, icon: entry.icon, children: [] };
      groups.set(entry.group, group);
      result.push(group);
    }
    group.children.push(entry);
  }
  return result;
}
