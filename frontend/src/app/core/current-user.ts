import { CreateReminder } from './create-reminder';
import { Injectable, inject, signal } from '@angular/core';
import { Observable, of, tap } from 'rxjs';

import { PlatformService } from '../api/generated/client';
import type { Me } from '../api/generated/client/model';

/**
 * The person using the app, as the backend reports it on /me.
 *
 * Screens show a button or menu item only when `can(action)` is true. The
 * backend decides the actions (`allowedActions`); the frontend never works
 * them out from roles.
 */
@Injectable({ providedIn: 'root' })
export class CurrentUser {
  private readonly reminder = inject(CreateReminder);
  private readonly api = inject(PlatformService);
  private readonly me = signal<Me | null>(null);

  /** The person, or null until load() has succeeded. */
  readonly profile = this.me.asReadonly();

  /** Reads /me once; later calls reuse the answer. */
  load(): Observable<Me> {
    const known = this.me();
    if (known) {
      return of(known);
    }
    return this.api.getMe().pipe(
      tap((me) => {
        this.me.set(me);
        this.reminder.restore(me.userId);
      }),
    );
  }

  /** Whether the backend currently allows this person the action. */
  can(action: string): boolean {
    return this.me()?.allowedActions.includes(action) ?? false;
  }
}
