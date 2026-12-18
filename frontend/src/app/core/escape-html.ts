const entities: Readonly<Record<string, string>> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

/**
 * `text` written as HTML that shows exactly `text`. For the ng-zorro
 * inputs that render a string as HTML (`[innerHTML]`, sanitized but still
 * HTML): the string title and content of NzModalService dialogs and the
 * string content of NzMessageService messages. Without it a person named
 * `<b>Amy</b>` shows as a bold "Amy", and `&amp;` as "&".
 *
 * The templates that pass such strings (ConfirmDialog, DialogForm) call
 * it themselves, so pages pass plain text. A page that calls
 * NzMessageService with a name or the backend's text calls it too.
 */
export function escapeHtml(text: string): string {
  return text.replace(/[&<>"']/g, (character) => entities[character]);
}
