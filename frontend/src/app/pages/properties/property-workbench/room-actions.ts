import { computed, inject } from '@angular/core';
import type { Room } from '../../../api/generated/client/model';
import { common } from '../../../core/shared-text';
import { ConfirmDialog } from '../../../templates/confirm-dialog/confirm-dialog';
import { RoomWalkthrough } from '../room-walkthrough';
import { roomTitle } from './workbench-items';

const changes = [
  {
    action: 'leasing.room.deactivate',
    verb: common.deactivate,
    consequence: '停用後不能再建立新租約，資料會保留，之後可以恢復。',
  },
  {
    action: 'leasing.room.restore',
    verb: common.restore,
    consequence: '恢復後可以再出租。',
  },
] as const;

export function roomAction(selected: () => Room | null) {
  const dialog = inject(ConfirmDialog);
  const api = inject(RoomWalkthrough);
  return computed(() => {
    const room = selected();
    if (!room) return null;
    const change = changes.find(({ action }) => room.allowedActions.includes(action));
    if (!change) return null;
    const { verb, consequence, action } = change;
    const name = roomTitle(room);
    return {
      verb,
      confirm: () =>
        dialog.open({
          question: `確定要${verb} ${name} 嗎？`,
          consequence,
          verb,
          destructive: false,
          request: () => api.act(room, action),
          success: `已${verb} ${name}`,
          // Both list streams and the detail already observe the changed record.
          done: () => undefined,
        }),
    };
  });
}
