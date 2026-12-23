import type { FacilityCategory, FacilityStatus } from '../../api/generated/client/model';

export const categories: Record<FacilityCategory, string> = {
  room: '房間設備',
  public: '公共設施',
};
export const statuses: Record<FacilityStatus, string> = { active: '使用中', inactive: '已停用' };
