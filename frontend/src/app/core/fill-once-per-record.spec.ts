import {
  ApplicationRef,
  createEnvironmentInjector,
  EnvironmentInjector,
  resource,
  runInInjectionContext,
  signal,
} from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { fillOncePerRecord } from './fill-once-per-record';

describe('fillOncePerRecord', () => {
  // The backend's people, by id; a test changes one to see a reload.
  let people: Record<string, { name: string }>;
  let filled: string[];

  beforeEach(() => {
    people = { a: { name: 'Amy' }, b: { name: 'Bob' } };
    filled = [];
  });

  function setUp() {
    const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const record = signal('a');
    const person = runInInjectionContext(injector, () => {
      const loaded = resource({
        params: () => record(),
        loader: async ({ params }) => ({ ...people[params] }),
      });
      fillOncePerRecord(record, loaded, ({ name }) => filled.push(name));
      return loaded;
    });
    return { record, person };
  }

  // Lets the loads finish and the effects run.
  async function settle(): Promise<void> {
    await TestBed.inject(ApplicationRef).whenStable();
    TestBed.tick();
  }

  it('fills on the first load, not on a reload of the same record, and again for another', async () => {
    const { record, person } = setUp();
    await settle();
    expect(filled).toEqual(['Amy']);

    people['a'] = { name: 'Amy Lin' };
    person.reload();
    await settle();
    expect(person.value()).toEqual({ name: 'Amy Lin' });
    expect(filled).toEqual(['Amy']);

    record.set('b');
    await settle();
    expect(filled).toEqual(['Amy', 'Bob']);
  });

  it('fills again when the page comes back to a record it left', async () => {
    const { record } = setUp();
    await settle();
    record.set('b');
    await settle();
    record.set('a');
    await settle();
    expect(filled).toEqual(['Amy', 'Bob', 'Amy']);
  });

  // A resource with a defaultValue has a value while it loads: the
  // default, not the record's.
  it('waits for the record to load when the resource has a default', async () => {
    const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const record = signal('a');
    // Each load waits until the test answers it.
    const answers: Record<string, (person: { name: string }) => void> = {};
    runInInjectionContext(injector, () => {
      const loaded = resource({
        params: () => record(),
        loader: ({ params }) => new Promise<{ name: string }>((r) => (answers[params] = r)),
        defaultValue: { name: '(default)' },
      });
      fillOncePerRecord(record, loaded, ({ name }) => filled.push(name));
    });
    TestBed.tick();
    expect(filled).toEqual([]);
    answers['a'](people['a']);
    await settle();
    expect(filled).toEqual(['Amy']);

    record.set('b');
    TestBed.tick();
    expect(filled).toEqual(['Amy']);
    answers['b'](people['b']);
    await settle();
    expect(filled).toEqual(['Amy', 'Bob']);
  });
});
