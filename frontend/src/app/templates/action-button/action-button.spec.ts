import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { vi } from 'vitest';

import { RowActions } from '../list/row-actions';
import { ActionButton } from './action-button';

const reason = '這位客戶是物業的房東或聯絡人，不能刪除';

@Component({
  imports: [ActionButton, NzButtonModule, RowActions],
  template: `
    <input aria-label="名稱" />
    <app-row-actions>
      <button nz-button type="button" nzSize="small" nzDanger>刪除</button>
      <app-action-button
        text="刪除"
        size="small"
        [danger]="true"
        [disabled]="disabled()"
        [reason]="message()"
        (activate)="remove()"
      />
    </app-row-actions>
    <app-action-button text="結束代管" reason="仍有租約" />
  `,
})
class Host {
  readonly disabled = signal(false);
  readonly message = signal<string | null>(reason);
  readonly remove = vi.fn();
}

function setup(message: string | null = reason) {
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  host.message.set(message);
  fixture.detectChanges();
  const root: HTMLElement = fixture.nativeElement;
  const action = root.querySelector('app-action-button')!;
  const button = () => action.querySelector('button')!;
  const wrapper = () => action.querySelector<HTMLElement>('[role="button"]')!;
  return { fixture, host, root, action, button, wrapper };
}

function description(element: HTMLElement) {
  const id = element.getAttribute('aria-describedby');
  expect(id).toBeTruthy();
  return document.getElementById(id!)?.textContent;
}

function tooltip() {
  return document.querySelector('.ant-tooltip-inner')?.textContent;
}

function press(target: EventTarget, key: string) {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
  target.dispatchEvent(event);
  return event;
}

describe('ActionButton', () => {
  it('renders the same small danger button as its neighbour without a reason', () => {
    const { root, button, wrapper, host } = setup(null);
    expect(wrapper()).toBeNull();
    expect(button().classList).toEqual(root.querySelector('button')!.classList);
    expect(button().type).toBe('button');
    expect(button().disabled).toBe(false);
    expect(button().textContent?.trim()).toBe('刪除');
    button().click();
    expect(host.remove).toHaveBeenCalledOnce();
  });

  it('disables the native button without a tooltip or activation', async () => {
    const { fixture, host, button, wrapper } = setup(null);
    host.disabled.set(true);
    await fixture.whenStable();
    expect(wrapper()).toBeNull();
    expect(button().disabled).toBe(true);
    button().dispatchEvent(new MouseEvent('mouseenter'));
    button().click();
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
    expect(host.remove).not.toHaveBeenCalled();
  });

  it('keeps the reason and tooltip when disabled is also true', async () => {
    const { fixture, host, wrapper, button } = setup();
    host.disabled.set(true);
    await fixture.whenStable();
    expect(button().disabled).toBe(true);
    expect(description(wrapper())).toBe(reason);
    wrapper().focus();
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
  });

  it('exposes one named disabled button with its own description per action', () => {
    const { root, action, button, wrapper } = setup();
    expect(wrapper().getAttribute('aria-label')).toBe('刪除');
    expect(wrapper().getAttribute('aria-disabled')).toBe('true');
    expect(description(wrapper())).toBe(reason);
    const other = root.querySelectorAll<HTMLElement>('[role="button"]')[1];
    expect(description(other)).toBe('仍有租約');
    expect(button().disabled).toBe(true);
    expect(button().hasAttribute('inert')).toBe(false);
    expect(button().getAttribute('aria-hidden')).toBe('true');
    expect(button().textContent?.trim()).toBe('刪除');
    expect(wrapper().tabIndex).toBe(0);
    expect(button().tabIndex).toBe(-1);
    expect([...action.querySelectorAll('[tabindex="0"], button:enabled')]).toEqual([wrapper()]);
    wrapper().focus();
    button().focus();
    expect(document.activeElement).toBe(wrapper());
  });

  it('shows the reason on hover and hides it on leave or Escape without focus', async () => {
    const { fixture, wrapper } = setup();
    expect(tooltip()).toBeUndefined();
    wrapper().dispatchEvent(new MouseEvent('mouseenter'));
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
    press(document, 'Escape');
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
    wrapper().dispatchEvent(new MouseEvent('mouseleave'));
    wrapper().dispatchEvent(new MouseEvent('mouseenter'));
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
    wrapper().dispatchEvent(new MouseEvent('mouseleave'));
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
  });

  it('shows the reason on focus and hides it on blur or Escape', async () => {
    const { fixture, wrapper } = setup();
    wrapper().focus();
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
    press(wrapper(), 'Escape');
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
    expect(document.activeElement).toBe(wrapper());
    expect(description(wrapper())).toBe(reason);
    wrapper().blur();
    wrapper().focus();
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
    wrapper().blur();
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
  });

  it('stops Escape only while the tooltip is open', async () => {
    const { fixture, root, wrapper } = setup();
    const dialog = vi.fn();
    root.addEventListener('keydown', dialog);
    wrapper().focus();
    await fixture.whenStable();
    expect(tooltip()).toBe(reason);
    expect(press(wrapper(), 'Escape').defaultPrevented).toBe(true);
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
    expect(dialog).not.toHaveBeenCalled();
    expect(press(wrapper(), 'Escape').defaultPrevented).toBe(false);
    expect(dialog).toHaveBeenCalledOnce();
  });

  it('blocks click, Enter and Space without activating the action or its row', () => {
    const { host, action, wrapper, button } = setup();
    const row = vi.fn();
    action.addEventListener('click', row);
    action.addEventListener('keydown', row);
    button().click();
    wrapper().click();
    expect(press(wrapper(), 'Enter').defaultPrevented).toBe(true);
    expect(press(wrapper(), ' ').defaultPrevented).toBe(true);
    expect(row).not.toHaveBeenCalled();
    expect(host.remove).not.toHaveBeenCalled();
  });

  it('keeps focus on another input when a reason appears and disappears', async () => {
    const { fixture, host, root, wrapper } = setup(null);
    const input = root.querySelector('input')!;
    input.focus();
    expect(document.activeElement).toBe(input);

    host.message.set(reason);
    await fixture.whenStable();
    expect(description(wrapper())).toBe(reason);
    expect(document.activeElement).toBe(input);

    host.message.set(null);
    await fixture.whenStable();
    expect(wrapper()).toBeNull();
    expect(document.activeElement).toBe(input);
  });

  it('switches when a reason appears, changes or disappears while visible', async () => {
    const { fixture, host, wrapper, button } = setup('');
    expect(button().disabled).toBe(false);
    button().focus();
    expect(document.activeElement).toBe(button());
    host.message.set(reason);
    await fixture.whenStable();
    expect(button().disabled).toBe(true);
    expect(document.activeElement).toBe(wrapper());
    expect(tooltip()).toBe(reason);
    host.message.set('仍有 <A> & B');
    await fixture.whenStable();
    expect(description(wrapper())).toBe('仍有 <A> & B');
    expect(tooltip()).toBe('仍有 <A> & B');
    host.message.set(null);
    await fixture.whenStable();
    expect(tooltip()).toBeUndefined();
    expect(wrapper()).toBeNull();
    expect(document.activeElement).toBe(button());
    button().click();
    expect(host.remove).toHaveBeenCalledOnce();
  });
});
