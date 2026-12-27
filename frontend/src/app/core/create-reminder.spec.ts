import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { Subject } from 'rxjs';

import { App } from '../app';
import { CreateReminderAlert } from '../templates/create-reminder/create-reminder-alert';
import { CreateReminder } from './create-reminder';
import { IdempotentSubmission } from './idempotency-key';
import { pageNames } from './shared-text';

describe('create reminder after session expiry', () => {
  const destination = { name: '新增客戶', listName: pageNames.parties, list: '/parties' } as const;
  const sentAt = '2026-11-01T06:32:00.000Z';
  const key = 'stds.unconfirmed.alice';
  let reminder: CreateReminder;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'parties', component: CreateReminderAlert },
          { path: 'users', component: CreateReminderAlert },
        ]),
      ],
    });
    reminder = TestBed.inject(CreateReminder);
    reminder.restore('alice');
  });

  afterEach(() => {
    sessionStorage.removeItem(key);
    vi.useRealTimers();
  });

  function expire(retry: boolean) {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(sentAt));
    const requests: Subject<void>[] = [];
    const creation = TestBed.runInInjectionContext(
      () =>
        new IdempotentSubmission(destination, () => {
          const request = new Subject<void>();
          requests.push(request);
          return request;
        }),
    );
    const observer = { error: () => undefined };
    creation.submit({ name: 'private' }).subscribe(observer);
    if (retry) {
      requests[0].error(new HttpErrorResponse({ status: 0 }));
      vi.advanceTimersByTime(60000);
      creation.resend().subscribe(observer);
    }
    requests.at(-1)?.error(new HttpErrorResponse({ status: 401 }));
    vi.useRealTimers();
    return creation;
  }

  it('treats an initial 401 as a refusal without a reminder', () => {
    expect(expire(false).outcomeUnknown()).toBe(false);
    expect(sessionStorage.getItem(key)).toBeNull();
    reminder.restore('alice');
    expect(reminder.visible()).toBeNull();
  });

  it('stores only the destination and original time in this tab on a retry 401', () => {
    expect(expire(true).outcomeUnknown()).toBe(true);
    expect(JSON.parse(sessionStorage.getItem(key)!)).toEqual({ ...destination, sentAt });
    expect(localStorage.getItem(key)).toBeNull();
    expect(reminder.visible()).toBeNull();
    const reloaded = new CreateReminder();
    reloaded.restore('alice');
    expect(reloaded.visible()).toEqual({ ...destination, sentAt });
  });

  it('clears the reminder on a different login, even if the original user returns', () => {
    expire(true);
    reminder.restore('bob');
    expect(reminder.visible()).toBeNull();
    expect(sessionStorage.getItem(key)).toBeNull();
    reminder.restore('alice');
    expect(reminder.visible()).toBeNull();
  });

  it('uses the confirmation page name supplied for a room', async () => {
    reminder.remember({ name: '新增房間', listName: '物業工作台', list: '/workbench' }, sentAt);
    reminder.restore('alice');
    const fixture = TestBed.createComponent(CreateReminderAlert);
    fixture.detectChanges();
    await fixture.whenStable();
    const root: HTMLElement = fixture.nativeElement;
    const link = root.querySelector('a');
    expect(link?.textContent.trim()).toBe('前往物業工作台');
    expect(link?.getAttribute('href')).toBe('/workbench');
  });

  for (const action of ['知道了', '前往客戶', 'menu']) {
    it('clears the reminder via ' + action, async () => {
      expire(true);
      reminder.restore('alice');
      const fixture = TestBed.createComponent(App);
      const router = TestBed.inject(Router);
      fixture.detectChanges();
      await router.navigateByUrl(action === 'menu' ? '/users' : '/parties');
      await fixture.whenStable();
      const root: HTMLElement = fixture.nativeElement;
      expect(root.textContent).toContain('有一筆新增尚未確認結果');
      expect(root.textContent).toContain('2026-11-01 14:32');
      expect(root.querySelector('a')?.getAttribute('href')).toBe('/parties');
      if (action === 'menu') {
        await router.navigateByUrl('/parties?page=2');
      } else {
        const button = root.querySelector(action === '知道了' ? 'button' : 'a')!;
        expect(button.textContent.trim()).toBe(action);
        (button as HTMLElement).click();
      }
      await fixture.whenStable();
      expect(root.querySelector('nz-alert')).toBeNull();
      expect(sessionStorage.getItem(key)).toBeNull();
    });
  }
});
