import { Injectable, signal } from '@angular/core';

export interface CreateDestination {
  name: `新增${string}`;
  listName: string;
  list: string;
}

interface Reminder extends CreateDestination {
  sentAt: string;
}

const prefix = 'stds.unconfirmed.';

@Injectable({ providedIn: 'root' })
export class CreateReminder {
  private key?: string;
  private readonly current = signal<Reminder | null>(null);
  readonly visible = this.current.asReadonly();

  // Scope the storage key to /me. Never restore a previous user's reminder.
  restore(userId: string): void {
    this.current.set(null);
    this.key = userId ? prefix + userId : undefined;
    try {
      for (const key of Object.keys(sessionStorage)) {
        if (key.startsWith(prefix) && key !== this.key) sessionStorage.removeItem(key);
      }
      if (!this.key) return;
      const raw = sessionStorage.getItem(this.key);
      if (!raw) return;
      const value: Reminder = JSON.parse(raw);
      if (
        typeof value.name !== 'string' ||
        typeof value.sentAt !== 'string' ||
        typeof value.listName !== 'string' ||
        typeof value.list !== 'string' ||
        !value.list.startsWith('/')
      ) {
        this.dismiss();
        return;
      }
      this.current.set(value);
    } catch {
      this.dismiss();
    }
  }

  remember({ name, listName, list }: CreateDestination, sentAt: string): void {
    if (!this.key) return;
    try {
      sessionStorage.setItem(this.key, JSON.stringify({ name, listName, list, sentAt }));
    } catch {
      // Storage may be blocked. Preserve the original HTTP error.
    }
  }

  dismiss(): void {
    this.current.set(null);
    try {
      if (this.key) sessionStorage.removeItem(this.key);
    } catch {
      // Storage may be blocked.
    }
  }
}
