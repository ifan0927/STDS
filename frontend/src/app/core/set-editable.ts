import { AbstractControl } from '@angular/forms';

/**
 * Enables or disables a control (or a whole form) only when its state
 * differs. enable() and disable() re-run the control's validators, which
 * drops the backend's errors on it; so applyEditable running again with
 * the same answer leaves those errors in place.
 */
export function setEditable(control: AbstractControl, editable: boolean): void {
  if (editable && control.disabled) {
    control.enable();
  } else if (!editable && control.enabled) {
    control.disable();
  }
}
