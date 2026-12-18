import { UserStatus } from '../../../api/generated/client/model';

/**
 * How each status reads on screen. Formatting only: what a status allows
 * is decided by the backend.
 */
export const userStatusLabels: Record<UserStatus, string> = {
  pending: '待開通',
  active: '有效',
  inactive: '已停用',
};

/** The tag colour of each status: ng-zorro's status colours only. */
export const userStatusColors: Record<UserStatus, 'success' | 'warning' | 'default'> = {
  pending: 'warning',
  active: 'success',
  inactive: 'default',
};
