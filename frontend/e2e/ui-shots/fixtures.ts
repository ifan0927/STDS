import { addMonths, formatISO, parseISO, subDays } from 'date-fns';
import type {
  LeaseDetails,
  FacilityList,
  PropertyListItem,
  Room,
  WorkbenchRoom,
  WorkbenchLease as Lease,
  WorkbenchRow,
  WorkbenchList,
  Me,
  Problem,
  RoleList,
  User,
  UserList,
} from '../../src/app/api/generated/client/model';
import type { ApiReply } from './harness';

// Fixed answers of the backend for the screenshots, typed by the generated
// client so they keep to the contract. The data is made up, and uneven on
// purpose: names of very different lengths, a long email, a person with no
// role, every status.

/** An administrator who may do everything the people screens offer. */
export const adminMe: Me = {
  userId: '0193f0a0-0000-7000-8000-000000000001',
  email: 'chen.admin@example.test',
  displayName: '陳管理',
  roles: ['admin'],
  allowedActions: [
    'leasing.facility.list',
    'leasing.facility.create',
    'platform.user.list',
    'platform.user.view',
    'platform.user.create',
    'platform.user.update',
    'platform.user.deactivate',
    'platform.user.assign_roles',
  ],
};

export const roles: RoleList = {
  items: [
    { code: 'admin', name: '系統管理員' },
    { code: 'scrivener_staff', name: '代書員工' },
    { code: 'leasing_staff', name: '租賃員工' },
  ],
};

const allActions: User['allowedActions'] = [
  'platform.user.update',
  'platform.user.assign_roles',
  'platform.user.deactivate',
];

function person(n: number, fields: Partial<User> & Pick<User, 'displayName' | 'email'>): User {
  return {
    id: `0193f0a0-0000-7000-8000-${String(n).padStart(12, '0')}`,
    status: 'active',
    roles: ['leasing_staff'],
    createdAt: '2026-03-02T01:05:00Z',
    allowedActions: allActions,
    emailEditable: false,
    ...fields,
  };
}

export const people: User[] = [
  person(2, { displayName: '王小明', email: 'wang.xm@example.test' }),
  person(3, {
    displayName: '歐陽陳美玲',
    email: 'ouyang.chen.meiling.banqiao.leasing.team2@example.test',
    roles: ['leasing_staff', 'scrivener_staff'],
    createdAt: '2025-11-30T16:20:00Z',
  }),
  person(4, {
    displayName: '林',
    email: 'lin@example.test',
    status: 'pending',
    roles: [],
    emailEditable: true,
    createdAt: '2026-12-17T23:59:00Z',
  }),
  person(5, {
    displayName: 'Alexandra Featherstonehaugh-Montgomery',
    email: 'alexandra.fm@example.test',
    roles: ['admin', 'leasing_staff', 'scrivener_staff'],
    createdAt: '2024-01-10T02:00:00Z',
  }),
  person(6, {
    displayName: '張家豪（板橋租賃服務中心第二營運組）',
    email: 'chang.ch@example.test',
    status: 'inactive',
    roles: ['scrivener_staff'],
    allowedActions: ['platform.user.update'],
    createdAt: '2025-06-01T00:00:00Z',
  }),
  person(7, { displayName: '李 小 華', email: 'lee.sh@example.test', roles: ['scrivener_staff'] }),
  person(8, {
    displayName: '黃志明',
    email: 'huang.cm@example.test',
    status: 'pending',
    roles: [],
    emailEditable: true,
    createdAt: '2026-12-18T03:35:00Z',
  }),
  person(9, { displayName: '吳淑芬', email: 'wu.sf@example.test', roles: ['admin'] }),
];

export const peoplePage: UserList = { items: people, page: 1, pageSize: 20, total: 8 };
export const noPeople: UserList = { items: [], page: 1, pageSize: 20, total: 0 };

/** A backend failure as the backend writes it (ADR 0014). */
export function problem(
  status: number,
  title: string,
  code: string,
  errors?: Problem['errors'],
): ApiReply {
  const json: Problem = { type: 'about:blank', title, status, code, ...(errors ? { errors } : {}) };
  return { status, contentType: 'application/problem+json', json };
}

/** Answers every screen after login needs: who is logged in, and the role names. */
export const loggedIn = {
  'GET /api/v1/me': { json: adminMe },
  'GET /api/v1/roles': { json: roles },
} as const satisfies Record<string, ApiReply>;

export const facilityPage: FacilityList = {
  page: 1,
  pageSize: 20,
  total: 10,
  items: ['冷氣', '床組', '書桌', '椅子', '矮櫃', '衣櫥', '電視', '洗衣機', '門禁設備', '電梯'].map(
    (name, index) => ({
      id: `0193f0a0-0000-7000-8000-00000000001${index}`,
      name,
      category: index < 7 ? 'room' : 'public',
      status: index === 3 ? 'inactive' : 'active',
      allowedActions:
        index === 3
          ? ['leasing.facility.restore']
          : ['leasing.facility.rename', 'leasing.facility.deactivate'],
    }),
  ),
};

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
const starts: Record<number, string> = {
  1: '2025-12-26',
  2: '2006-11-29',
  3: '2025-11-28',
  4: '2025-12-29',
  5: '2026-01-10',
  6: '2026-02-27',
  7: '2026-02-28',
  27: '2025-08-31',
  53: '2026-01-19',
};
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
    startDate: starts[n] ?? '2027-01-01',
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
export function leaseDetails(item: Lease, room: WorkbenchRoom): LeaseDetails {
  const { id, startDate, endDate, status, daysToEnd, tenantName } = item;
  const long = id === uuid(1002);
  const amount = id === uuid(1007) ? 0 : 11600;
  const paid = status === 'active' && amount > 0;
  const date = (day: Date) => formatISO(day, { representation: 'date' });
  const start = parseISO(startDate);
  return {
    id,
    startDate,
    endDate,
    status,
    daysToEnd,
    room: {
      id: room.id,
      number: room.number,
      propertyId: room.propertyId,
      propertyDisplayName: room.propertyDisplayName,
    },
    tenant: {
      id: uuid(701),
      name: tenantName,
      identityType: 'national_id',
      identityDisplay: 'A12*****89',
      phones: long ? ['0912-345-678', '02-2345-6789'] : ['0912-345-678'],
    },
    cycle: 'monthly',
    billingHalfMonths: 2,
    monthlyRent: 5800,
    amountDue: 5800,
    rentTotalAmount: long ? 1392000 : 69600,
    deposit: {
      amount,
      dueDate: startDate,
      receivedAmount: paid ? amount : 0,
      receipts: paid
        ? [
            {
              id: uuid(702),
              amount,
              method: id === uuid(1006) ? 'cash' : 'transfer',
              receivedDate: startDate,
              handlerName: '林雅琪',
            },
          ]
        : [],
    },
    rentCharges: Array.from({ length: long ? 240 : 12 }, (_, i) => {
      const dueDate = date(addMonths(start, i));
      return {
        startDate: dueDate,
        endDate: date(subDays(addMonths(start, i + 1), 1)),
        dueDate,
        amountDue: 5800,
      };
    }),
    allowedActions: [],
    blockedActions: [],
  };
}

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
    facilities: [
      { id: uuid(800), name: '冷氣', status: 'active' },
      { id: uuid(801), name: '冰箱', status: 'active' },
    ],
    note: '',
    allowedActions: [
      'leasing.room.update',
      index === 8 ? 'leasing.room.restore' : 'leasing.room.deactivate',
    ],
    blockedActions: [],
  };
});

export function workbenchPage(rooms: WorkbenchRoom[], page = 1): WorkbenchList {
  return {
    items: rooms
      .slice((page - 1) * 100, page * 100)
      .map(({ id, number, propertyId, propertyDisplayName, status }): WorkbenchRow => ({
        room: { id, number, propertyId, propertyDisplayName, status },
        allowedActions: [],
      })),
    page,
    pageSize: 100,
    total: rooms.length,
  };
}

const expiring = [3, 2, 1, 4, 5, 53, 6, 27].map((n) => rooms[n - 1]);
const vacant = rooms.filter((_, i) => i >= 9 && i !== 26 && i !== 52);

export const activeLeasePath = 'GET /api/v1/leases/' + leases[5][0].id;
export const workbenchReplies = {
  ...Object.fromEntries(
    Object.entries(leases).flatMap(([number, group]) =>
      group.map((item) => [
        'GET /api/v1/leases/' + item.id,
        { json: leaseDetails(item, rooms[Number(number) - 1]) },
      ]),
    ),
  ),
  'GET /api/v1/properties': {
    json: { items: properties, total: properties.length, page: 1, pageSize: 100 },
  },
  ...Object.fromEntries(rooms.map((room) => ['GET /api/v1/rooms/' + room.id, { json: room }])),
  'GET /api/v1/rooms': { json: { items: [], total: 0, page: 1, pageSize: 100 } },
  'GET /api/v1/workbench-rows': (query: URLSearchParams) => {
    const view = query.get('view');
    const property = query.get('propertyId');
    const ordered = view === 'expiring' ? expiring : view === 'vacant' ? vacant : rooms;
    const roomId = query.get('roomId');
    const q = query.get('q')?.toLowerCase();
    const selected = ordered.filter(
      (room) => (!property || room.propertyId === property) && (!roomId || room.id === roomId),
    );
    const rows: WorkbenchRow[] = selected.flatMap((room) => {
      const group = leases[rooms.indexOf(room) + 1] ?? [];
      const choices = roomId || q ? group : group.slice(0, 1);
      const base = { room, allowedActions: [] };
      if (!choices.length) return !q || room.number.toLowerCase().includes(q) ? [base] : [];
      return choices
        .filter(
          (item) =>
            !q || [room.number, item.tenantName].some((value) => value.toLowerCase().includes(q)),
        )
        .map((lease) => ({ ...base, lease }));
    });
    const page = Number(query.get('page'));
    const items = rows.slice((page - 1) * 100, page * 100);
    return { json: { items, page, pageSize: 100, total: rows.length } satisfies WorkbenchList };
  },
};
