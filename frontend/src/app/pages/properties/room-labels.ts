import type { RoomStatus, RoomType } from '../../api/generated/client/model';

export const roomTypes: Record<RoomType, string> = {
  suite: '套房',
  shared: '雅房',
  apartment: '公寓',
  house: '透天',
  parking: '車位',
};
export const roomStatuses: Record<RoomStatus, { label: string; color: 'success' | 'default' }> = {
  rentable: { label: '可出租', color: 'success' },
  inactive: { label: '已停用', color: 'default' },
};
export const inactiveFacility = '（已停用）';
