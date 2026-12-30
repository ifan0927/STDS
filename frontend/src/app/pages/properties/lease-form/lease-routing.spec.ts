import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of } from 'rxjs';
import { leaseDetails } from '../../../../../e2e/ui-shots/fixtures';
import { customer, leaseData, roomId, result } from '../../../../../e2e/ui-shots/lease-data';
import { LeasingService, PlatformService } from '../../../api/generated/client';
import { workbenchRoutes } from '../workbench.routes';
import { LeaseFormPage } from './lease-form-page';

describe('lease creation route', () => {
  async function open(action: string) {
    const { room, rows } = leaseData('3');
    const earlier = rows.items[0];
    const later = rows.items[2];
    const property = {
      id: room.propertyId,
      displayName: room.propertyDisplayName,
      status: 'managed',
    };
    let created = false;
    const api = {
      getRoom: () =>
        of({
          ...room,
          allowedActions: [],
          blockedActions: [],
          facilities: [],
          type: 'suite',
          note: '',
        }),
      getProperty: () => of(property),
      listProperties: () => of({ ...rows, items: [property], total: 1 }),
      listWorkbenchRows: (query: { roomId?: string }) => {
        const items = query.roomId && created ? [earlier, later] : [earlier];
        return of({ ...rows, items, total: items.length });
      },
      getParty: () => of(customer),
      previewRentPeriods: () => of(result(12, 69600)),
      createLease: () => {
        created = true;
        return of({ id: later.lease!.id, roomId });
      },
      getLease: vi.fn(() => of(leaseDetails(later.lease!, room))),
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter(workbenchRoutes, withComponentInputBinding()),
        provideNzDateFnsAdapter({ locale: zhTW }),
        provideNzIcons([PlusOutline]),
        {
          provide: PlatformService,
          useValue: { getMe: () => of({ allowedActions: [action, 'leasing.room.list'] }) },
        },
        { provide: LeasingService, useValue: api },
      ],
    });
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl(
      '/workbench/leases/new?room=' + roomId + '&property=' + property.id + '&view=vacant&tab=room',
      LeaseFormPage,
    );
    if (action === 'leasing.lease.create') {
      harness
        .routeNativeElement!.querySelector<HTMLInputElement>('[nzValue="existing"] input')!
        .click();
      harness.detectChanges();
    }
    return { page, harness, api, later, earlier };
  }

  it('denies preview-only access', async () => {
    const { harness } = await open('leasing.lease.preview_rent_periods');
    expect(harness.routeNativeElement!.textContent).toContain('您沒有檢視此頁的權限');
    expect(harness.routeNativeElement!.querySelector('form')).toBeNull();
  });

  it('allows create and opens the new lease while the list shows only the earlier one', async () => {
    const { page, harness, api, later, earlier } = await open('leasing.lease.create');
    const form = harness.routeNativeElement!.querySelector('form')!;
    page.fields.tenantId.setValue(customer.id);
    form.requestSubmit();
    await harness.fixture.whenStable();
    const root = harness.routeNativeElement!;
    const router = TestBed.inject(Router);
    expect(router.parseUrl(router.url).queryParams).toEqual({
      property: later.room.propertyId,
      view: 'all',
      room: roomId,
      lease: later.lease!.id,
    });
    expect(root.querySelector('[role=tab][aria-selected=true]')?.textContent.trim()).toBe('租約');
    const rows = root.querySelectorAll('app-selectable-list [role=option]');
    expect(rows).toHaveLength(1);
    expect(rows[0].textContent).toContain(earlier.lease!.tenantName);
    expect(root.querySelector('app-grid-item:last-child')?.textContent).toContain(
      later.lease!.tenantName,
    );
    expect(api.getLease).toHaveBeenCalledWith(later.lease!.id);
  });
});
