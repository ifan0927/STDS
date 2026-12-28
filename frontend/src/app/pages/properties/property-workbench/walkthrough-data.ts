import { inject, InjectionToken } from '@angular/core';
import { map, of } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { ListRoomsParams, PropertyListItem, Room } from '../../../api/generated/client/model';
import type { WorkbenchRow, View } from './workbench-items';

type Query = Omit<ListRoomsParams, 'q'> & { view?: View };
type Lease = NonNullable<WorkbenchRow['lease']>;

const names = ['和安大樓', '明德公寓', '東園大樓', '南山華廈', '春日社區', '海景公寓', '陽光大廈'];
const uuid = (n: number) => '0193f0a0-0000-7000-8000-' + String(n).padStart(12, '0');
const properties = names.map((displayName, i): PropertyListItem => ({
  id: uuid(i),
  displayName,
  status: 'managed',
  address: '示範路 1 號',
  landlordId: uuid(500 + i),
  landlordName: '安居置業',
  allowedActions: ['leasing.room.create'],
  blockedActions: [],
}));

// Snapshot on 2026-12-28. Membership and order are fixture data.
const longTenant =
  '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司';
function lease(
  n: number,
  tenantName: string,
  status: Lease['status'],
  endDate: string,
  daysToEnd: number,
  hasNext = false,
): Lease {
  return {
    id: uuid(1000 + n),
    tenantName,
    status,
    startDate: status === 'upcoming' ? '2027-01-01' : '2026-01-01',
    endDate,
    daysToEnd,
    hasNext,
  };
}
const leases: Record<number, Lease[]> = {
  1: [
    lease(1, '王小明', 'expired', '2026-12-25', -3, true),
    lease(181, '張文心', 'upcoming', '2027-12-31', 368),
  ],
  2: [lease(2, longTenant, 'expired', '2026-11-28', -30)],
  3: [lease(3, '林美月', 'expired', '2026-11-27', -31)],
  4: [lease(4, '徐國華', 'active', '2026-12-28', 0)],
  5: [lease(5, '陳小華', 'active', '2027-01-09', 12)],
  6: [lease(6, '何文清', 'active', '2027-02-26', 60)],
  7: [lease(7, '楊雅雯', 'active', '2027-02-27', 61)],
  8: [lease(8, '黃建成', 'upcoming', '2027-12-31', 368)],
  27: [lease(27, '郭明華', 'expired', '2026-08-30', -120)],
  53: [lease(53, '劉佳慧', 'active', '2027-01-18', 21)],
};
const rooms = Array.from({ length: 180 }, (_, index): Room => {
  const place = Math.floor(index / 26);
  const property = properties[place];
  const number = String.fromCharCode(65 + place) + String((index % 26) + 1).padStart(2, '0');
  return {
    id: uuid(100 + index),
    number: index === 2 ? 'A03景觀露台套房附獨立儲藏室及洗衣空間' : number,
    propertyId: property.id,
    propertyDisplayName: property.displayName,
    status: index === 8 ? 'inactive' : 'rentable',
    type: 'suite',
    floor: '2 樓',
    areaHundredths: 825,
    rents: [{ cycle: 'monthly', monthlyRent: 12800, billingHalfMonths: 2, amountDue: 12800 }],
    facilities: [],
    note: '',
    allowedActions: [],
    blockedActions: [],
  };
});
const rows = rooms.map(
  ({ id, number, propertyId, propertyDisplayName, status }, index): WorkbenchRow => {
    const current = leases[index + 1]?.[0];
    return {
      room: { id, number, propertyId, propertyDisplayName, status },
      ...(current ? { lease: current } : {}),
      allowedActions: [],
    };
  },
);
const byView = {
  all: rows,
  expiring: [3, 2, 1, 4, 5, 53, 6, 27].map((n) => rows[n - 1]),
  vacant: rows.filter((_, i) => i >= 9 && i !== 26 && i !== 52),
};
function pageOf<T>(items: T[], { page = 1, pageSize = 100 }: ListRoomsParams) {
  return of({
    page,
    pageSize,
    total: items.length,
    items: items.slice((page - 1) * pageSize, page * pageSize),
  });
}

// Existing HTTP fixtures exercise paging, failures and room actions through GET /rooms.
function roomFixtures() {
  const api = inject(LeasingService);
  return {
    listProperties: (params: ListRoomsParams) => api.listProperties(params),
    getRoom: (id: string) => api.getRoom(id),
    listRooms: (params: ListRoomsParams) => api.listRooms(params),
    listWorkbenchRows: ({ propertyId, page, pageSize }: Query) =>
      api.listRooms({ propertyId, page, pageSize }).pipe(
        map((page) => ({
          ...page,
          items: page.items.map((room): WorkbenchRow => ({ room, allowedActions: [] })),
        })),
      ),
  };
}
export const workbenchApi = new InjectionToken<ReturnType<typeof roomFixtures>>('Workbench API', {
  factory: roomFixtures,
});
export const walkthroughProvider = {
  provide: workbenchApi,
  useFactory: (): ReturnType<typeof roomFixtures> => {
    if (sessionStorage.getItem('roomFixtures')) return roomFixtures();
    return {
      listProperties: (params) => pageOf(properties, params),
      getRoom: (id) => of(rooms.find((room) => room.id === id)!),
      listRooms: (params) =>
        pageOf(
          rooms.filter(
            (room) =>
              (!params.propertyId || room.propertyId === params.propertyId) &&
              room.number.toLowerCase().includes(params.q?.toLowerCase() ?? ''),
          ),
          params,
        ),
      listWorkbenchRows: ({ view = 'all', propertyId, ...params }) =>
        pageOf(
          byView[view].filter(({ room }) => !propertyId || room.propertyId === propertyId),
          params,
        ),
    };
  },
};
