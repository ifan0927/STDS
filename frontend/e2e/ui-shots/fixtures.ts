import type {
  FacilityList,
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
