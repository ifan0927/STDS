import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { FacilityWalkthrough } from '../facility-walkthrough';
import { FacilityCreatePage } from './facility-create-page';

it('reuses the original facility and key only while the result is unknown', async () => {
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  const create = vi.spyOn(TestBed.inject(FacilityWalkthrough), 'create');
  const fixture = TestBed.createComponent(FacilityCreatePage);
  const page = fixture.componentInstance;
  await fixture.whenStable();
  page['save']();
  expect(page['form'].controls.name.getError('server')).toEqual(['請填寫名稱']);
  const body = { category: 'room', name: '結果未知' } as const;
  page['form'].setValue(body);
  page['save']();
  expect(page['form'].disabled).toBe(true);
  page['save']();
  expect(create).toHaveBeenCalledTimes(2);
  const key = create.mock.calls[1][1];
  expect(key).toBeTruthy();
  expect(key).not.toBe(create.mock.calls[0][1]);
  page['submission'].resend(page['recovery'].saved);
  expect(create).toHaveBeenNthCalledWith(3, body, key);
});
