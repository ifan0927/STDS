import { effect, Resource, Signal, untracked } from '@angular/core';

/**
 * Fills a form from its record once per record: when the record first
 * loads, and again when the page moves to another record (another id).
 * Not when the same record reloads: the frame keeps the form on a reload
 * (viewStateFor), and filling it again would overwrite what the person
 * typed and drop the backend's errors on the fields (setValue re-runs the
 * validators).
 *
 * `record` is the key `loaded` loads by (the form's FormSubmission record).
 * Only a value `loaded` has loaded for its current params fills the form
 * (status 'resolved', or 'local' after a set): the moment its params
 * change a resource is 'loading' again, and one with a defaultValue still
 * has a value then, the default. Call it in the constructor:
 *
 *   fillOncePerRecord(this.id, this.person, ({ email }) => this.form.setValue({ email }));
 */
export function fillOncePerRecord<T>(
  record: Signal<unknown>,
  loaded: Resource<T | undefined>,
  fill: (value: T) => void,
): void {
  // The record on screen, and whether the form has been filled from it.
  let shown: { record: unknown; filled: boolean } | undefined;
  effect(() => {
    const current = record();
    const status = loaded.status();
    const isLoaded = (status === 'resolved' || status === 'local') && loaded.hasValue();
    const value = isLoaded ? loaded.value() : undefined;
    if (shown === undefined || shown.record !== current) {
      shown = { record: current, filled: false };
    }
    if (shown.filled || value === undefined) {
      return;
    }
    shown.filled = true;
    // Untracked: what fill reads must not make this effect run again.
    untracked(() => fill(value));
  });
}
