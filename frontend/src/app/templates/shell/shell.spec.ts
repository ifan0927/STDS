import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import {
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  MenuUnfoldOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { firstValueFrom } from 'rxjs';

import type { Me } from '../../api/generated/client/model';
import { groupMenu, menu } from '../../app.menu';
import { routes } from '../../app.routes';
import { CurrentUser } from '../../core/current-user';
import { Shell, SHELL_MENU } from './shell';

describe('Shell', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        provideNzIcons([
          HomeOutline,
          LogoutOutline,
          MenuFoldOutline,
          MenuUnfoldOutline,
          TeamOutline,
          UserOutline,
        ]),
      ],
    });
  });

  // Logs `me` in and renders the shell.
  async function render(me: Me): Promise<HTMLElement> {
    const loaded = firstValueFrom(TestBed.inject(CurrentUser).load());
    TestBed.inject(HttpTestingController).expectOne('/api/v1/me').flush(me);
    await loaded;
    const fixture = TestBed.createComponent(Shell);
    await fixture.whenStable();
    return fixture.nativeElement as HTMLElement;
  }

  // Logs `me` in, renders the shell, and returns its text.
  async function renderFor(me: Me): Promise<string> {
    return (await render(me)).textContent ?? '';
  }

  const amy: Me = {
    userId: 'u1',
    email: 'amy@example.com',
    displayName: 'Amy',
    roles: ['admin'],
    allowedActions: ['platform.user.list'],
  };

  it('shows the person and the 人員管理 menu item when the backend allows the list', async () => {
    const text = await renderFor(amy);
    expect(text).toContain('Amy');
    expect(text).toContain('人員管理');
    expect(text).toContain('登出');
  });

  it.each(['admin', 'leasing_staff'] as const)(
    'shows facilities under 租賃 for %s',
    async (role) => {
      const shell = await render({
        ...amy,
        roles: [role],
        allowedActions: ['leasing.facility.list'],
      });
      const leasing = shell.querySelector('nav [nz-submenu]');
      expect(leasing?.textContent).toContain('租賃');
      expect(leasing?.querySelector('a[href="/facilities"]')?.textContent).toContain('設施清單');
    },
  );

  it.each([{ roles: [] }, { roles: ['scrivener_staff'] }] satisfies Pick<Me, 'roles'>[])(
    'hides the leasing menu for $roles',
    async ({ roles }) => {
      const shell = await render({ ...amy, roles, allowedActions: [] });
      expect(shell.textContent).not.toContain('租賃');
      expect(shell.textContent).not.toContain('設施清單');
      expect(shell.querySelector('a[href="/facilities"]')).toBeNull();
    },
  );

  it('keeps 人員管理 as a top-level link with its team icon', async () => {
    const shell = await render({
      ...amy,
      allowedActions: ['platform.user.list', 'leasing.facility.list'],
    });
    const link = shell.querySelector('nav > ul > li[nz-menu-item] > span > a[href="/users"]');
    expect(link?.querySelector('nz-icon[aria-label="team"]')).toBeTruthy();
    expect(link?.querySelector('span')?.textContent).toBe('人員管理');
  });

  it('combines two entries in 租賃 into one submenu in menu order', () => {
    const first = { group: 'leasing' as const, path: '/a', label: 'A', action: 'a' };
    const second = { ...first, path: '/b', label: 'B', action: 'b' };
    expect(groupMenu([first, second])).toEqual([
      { label: '租賃', icon: 'home', children: [first, second] },
    ]);
  });

  const facilities = {
    group: 'leasing',
    path: '/facilities',
    label: '設施清單',
    action: 'leasing.facility.list',
  } as const;
  const people = { path: '/users', label: '人員管理', icon: 'team', action: 'platform.user.list' };
  const later = { group: 'leasing', path: '/later', label: 'Later', action: 'later' } as const;
  const separated = [facilities, people, later];

  it('combines entries separated by an ungrouped link at the first group position', () => {
    expect(groupMenu(separated)).toEqual([
      { label: '租賃', icon: 'home', children: [facilities, later] },
      people,
    ]);
  });

  it('renders one 租賃 submenu containing both visible links in order', async () => {
    TestBed.overrideProvider(SHELL_MENU, { useValue: separated });
    const shell = await render({ ...amy, allowedActions: separated.map((entry) => entry.action) });
    const submenus = shell.querySelectorAll('nav [nz-submenu]');
    expect(submenus).toHaveLength(1);
    expect(submenus[0].querySelector('[nz-submenu-title]')?.textContent?.trim()).toBe('租賃');
    expect(submenus[0].querySelector('[nz-submenu-title] nz-icon[aria-label="home"]')).toBeTruthy();
    expect(
      Array.from(submenus[0].querySelectorAll('a'), (link) => [
        link.getAttribute('href'),
        link.textContent,
      ]),
    ).toEqual([
      ['/facilities', '設施清單'],
      ['/later', 'Later'],
    ]);
  });

  it('keeps the 租賃 home icon when only the later link is visible', async () => {
    TestBed.overrideProvider(SHELL_MENU, { useValue: separated });
    const shell = await render({ ...amy, allowedActions: [later.action] });
    const submenu = shell.querySelector('nav [nz-submenu]');
    expect(submenu?.querySelector('[nz-submenu-title] nz-icon[aria-label="home"]')).toBeTruthy();
    expect(submenu?.querySelectorAll('a')).toHaveLength(1);
    expect(submenu?.querySelector('a')?.getAttribute('href')).toBe('/later');
  });

  it('logs out with a plain form post to /auth/logout', async () => {
    const form = (await render(amy)).querySelector('form');
    expect(form?.getAttribute('method')).toBe('post');
    expect(form?.getAttribute('action')).toBe('/auth/logout');
    expect(form?.querySelector('button[type="submit"]')?.textContent).toContain('登出');
  });

  it('hides 人員管理 when the backend does not allow the list', async () => {
    const text = await renderFor({ ...amy, roles: ['leasing_staff'], allowedActions: [] });
    expect(text).not.toContain('人員管理');
  });

  it('shows the system name above the menu, and STDS alone when the menu is folded', async () => {
    const shell = await render(amy);
    // The element right before the menu.
    const name = () => shell.querySelector('nav')?.previousElementSibling?.textContent?.trim();
    expect(name()).toBe('STDS 營運系統');

    const fold = shell.querySelector<HTMLButtonElement>('button[aria-label="收合選單"]');
    expect(fold).not.toBeNull();
    fold?.click();
    await TestBed.inject(ApplicationRef).whenStable();

    expect(name()).toBe('STDS');
    expect(shell.textContent).not.toContain('營運系統');
    expect(shell.querySelector('button[aria-label="展開選單"]')).not.toBeNull();
  });

  // Written out, not read from app.menu.ts: a mistyped path or action
  // there must fail here.
  it('links 人員管理 to /users when the backend allows platform.user.list', async () => {
    const shell = await render({ ...amy, allowedActions: ['platform.user.list'] });
    expect(shell.querySelector('nav a[href="/users"]')?.textContent).toContain('人員管理');
  });

  it.each(menu)('leads $label to a screen inside the shell ($path)', (entry) => {
    const shellRoute = routes.find((route) => route.component === Shell);
    const screens = (shellRoute?.children ?? []).map((route) => `/${route.path}`);
    expect(screens).toContain(entry.path);
  });

  it.each(menu)(
    'shows $label, linking to $path, when the backend allows $action',
    async (entry) => {
      const shell = await render({ ...amy, allowedActions: [entry.action] });
      const link = shell.querySelector(
        `nav a[href="${entry.path === '/workbench' ? '/workbench?view=due' : entry.path}"]`,
      );
      expect(link?.textContent).toContain(entry.label);
    },
  );

  it.each(menu)('hides $label when the backend does not allow $action', async (entry) => {
    const others = menu.map((e) => e.action).filter((action) => action !== entry.action);
    const shell = await render({ ...amy, allowedActions: others });
    expect(
      shell.querySelector(
        `nav a[href="${entry.path === '/workbench' ? '/workbench?view=due' : entry.path}"]`,
      ),
    ).toBeNull();
    // Whole link texts: 物業工作台 contains 物業.
    const links = Array.from(shell.querySelectorAll('nav a'), (a) => a.textContent.trim());
    expect(links).not.toContain(entry.label);
  });
});

// The shell shows an entry when /me allows its action; this checks that
// the same action also gets the person through the route's real guards, so
// the menu never offers a screen that turns them away.
describe('the menu with the real routes', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
  });

  it.each(menu)('lets a person allowed only $action open $path', async (entry) => {
    const loaded = firstValueFrom(TestBed.inject(CurrentUser).load());
    TestBed.inject(HttpTestingController)
      .expectOne('/api/v1/me')
      .flush({
        userId: 'u1',
        email: 'amy@example.com',
        displayName: 'Amy',
        roles: [],
        allowedActions: [entry.action],
      } satisfies Me);
    await loaded;

    // No outlet: the guards run and the page loads, but nothing renders.
    const router = TestBed.inject(Router);
    expect(await router.navigateByUrl(entry.path)).toBe(true);
    expect(router.url).toBe(entry.path);
  });
});
