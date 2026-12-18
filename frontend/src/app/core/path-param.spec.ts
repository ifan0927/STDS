import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import * as zod from 'zod';

import { checkedPathParam } from './path-param';

const id = '3f0c2a54-7d1e-4b8a-9c6f-2e5d8b1a0001';

@Component({ template: '' })
class Page {
  readonly id = checkedPathParam('id', zod.uuid());
}

describe('checkedPathParam', () => {
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'items/new', component: Page },
          { path: 'items/:id/edit', component: Page },
        ]),
      ],
    });
    harness = await RouterTestingHarness.create();
  });

  async function open(url: string) {
    return (await harness.navigateByUrl(url, Page)).id();
  }

  it('is absent when the route has no such parameter', async () => {
    expect(await open('/items/new')).toEqual({ status: 'absent' });
  });

  it('is the value when the contract accepts it', async () => {
    expect(await open(`/items/${id}/edit`)).toEqual({ status: 'valid', value: id });
  });

  it.each([
    ['encoded path separators', `/items/x%2F..%2F${id}/edit`],
    ['an encoded parent segment', '/items/%2E%2E/edit'],
    ['a value of another format', '/items/42/edit'],
  ])('is invalid, not absent, with %s', async (_, url) => {
    expect(await open(url)).toEqual({ status: 'invalid' });
  });
});
