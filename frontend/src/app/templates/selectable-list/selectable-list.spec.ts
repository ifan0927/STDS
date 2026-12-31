import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { NzTagComponent } from 'ng-zorro-antd/tag';
import { afterEach, vi } from 'vitest';

import { SelectableItem, SelectableList } from './selectable-list';

const west = { id: 'w', name: '西區' };
const east = { id: 'e', name: '東區' };
const items: SelectableItem[] = [
  { id: 'c', text: '丙', group: west },
  { id: 'a', text: '甲', group: west, status: { text: '已停用', color: 'warning' } },
  { id: 'b', text: '乙', group: east },
];

@Component({
  imports: [SelectableList],
  template: `
    <app-selectable-list
      label="地點"
      [items]="rows()"
      [selectedId]="selected()"
      [revealKey]="revealKey()"
      [searchLabel]="label()"
      [loading]="loading()"
      loadingText="讀取地點中"
      emptyText="沒有符合條件的地點"
      [error]="error()"
      (searchChange)="search($event)"
      (selectedIdChange)="select($event)"
    >
      <button type="button" listFilters (click)="filter()">篩選</button>
    </app-selectable-list>
  `,
})
class Host {
  readonly rows = signal(items);
  readonly revealKey = signal<string | undefined>(undefined);
  readonly selected = signal<string | null>(null);
  readonly label = signal<string | undefined>('搜尋地點');
  readonly loading = signal(false);
  readonly error = signal<string | undefined>(undefined);
  readonly select = vi.fn((id: string) => this.selected.set(id));
  readonly search = vi.fn();
  readonly filter = vi.fn();
}

function setup(selected: string | null = null) {
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  host.selected.set(selected);
  const root: HTMLElement = fixture.nativeElement;
  const render = () => fixture.detectChanges();
  render();
  const options = () => Array.from(root.querySelectorAll<HTMLElement>('[role="option"]'));
  const stops = () => options().filter((row) => row.tabIndex === 0);
  const input = root.querySelector('input')!;
  function type(value: string) {
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    render();
  }
  function key(key: string, target = document.activeElement!) {
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    target.dispatchEvent(event);
    render();
    return event;
  }
  return { fixture, host, root, render, options, stops, input, type, key };
}

describe('SelectableList', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const mixed = [items[0], { ...items[1], secondary: '山景大樓 2 樓' }, items[2]];

  function mixedList() {
    const list = setup();
    list.host.rows.set(mixed);
    list.render();
    return list;
  }

  it('declares a centred two-line layout with no gap or explicit row tracks', () => {
    const { options } = mixedList();
    const style = getComputedStyle(options()[1]);
    expect(style.alignContent).toBe('center');
    expect(style.gap).toBe('0px');
    expect(style.gridTemplateRows).not.toContain('fr');
    expect(style.gridTemplateRows).toBe('none');
  });

  it('sizes each row from its data and reads both lines before the status', () => {
    const { options, host, render } = mixedList();
    const heights = () => options().map((row) => getComputedStyle(row).height);
    expect(heights()).toEqual(['36px', '54px', '36px']);
    const row = options()[1];
    expect(Array.from(row.children, (child) => child.textContent?.trim())).toEqual([
      '甲',
      '山景大樓 2 樓',
      '已停用',
    ]);
    const secondary = row.querySelector<HTMLElement>('.secondary')!;
    expect(secondary.title).toBe(mixed[1].secondary);
    expect(secondary.classList.contains('ant-typography-secondary')).toBe(true);
    expect(getComputedStyle(secondary).gridColumn).toBe('1 / -1');
    expect(getComputedStyle(secondary).textOverflow).toBe('ellipsis');
    expect(getComputedStyle(secondary).whiteSpace).toBe('nowrap');
    expect(getComputedStyle(row.querySelector('nz-tag')!).gridArea).toBe('1 / 2');

    host.rows.set([items[0], items[1], { ...items[2], secondary: '天晴大廈' }]);
    render();
    expect(heights()).toEqual(['36px', '36px', '54px']);
    expect(options()[1].querySelector('.secondary')).toBeNull();
    expect(options()[2].querySelector('nz-tag')).toBeNull();
  });

  it('selects a two-line item by its second line and then a single-line item', () => {
    const { options, host, render } = mixedList();
    options()[1].querySelector<HTMLElement>('.secondary')!.click();
    render();
    expect(options()[1].getAttribute('aria-selected')).toBe('true');
    options()[0].click();
    render();
    expect(host.select.mock.calls).toEqual([['a'], ['c']]);
    expect(options()[1].getAttribute('aria-selected')).toBe('false');
    expect(options()[0].getAttribute('aria-selected')).toBe('true');
  });

  it('moves focus across mixed rows and group boundaries without selecting on arrows', () => {
    const { options, stops, host, key } = mixedList();
    const [first, second, third] = options();
    first.focus();
    key('ArrowDown');
    expect(document.activeElement).toBe(second);
    expect(stops()).toEqual([second]);
    key('Enter');
    key('ArrowDown');
    expect(document.activeElement).toBe(third);
    expect(host.select.mock.calls).toEqual([['a']]);
    key(' ');
    key('ArrowUp');
    expect(document.activeElement).toBe(second);
    expect(host.select.mock.calls).toEqual([['a'], ['b']]);
  });

  it('keeps sticky headings separate from mixed-height options', () => {
    const { root } = mixedList();
    const groups = Array.from(root.querySelectorAll('[role="group"]'));
    expect(groups.map((group) => group.querySelector('.heading')!.textContent)).toEqual([
      '西區',
      '東區',
    ]);
    expect(
      groups.map((group) => Array.from(group.children, (child) => getComputedStyle(child).height)),
    ).toEqual([
      ['36px', '36px', '54px'],
      ['36px', '36px'],
    ]);
    for (const group of groups) {
      expect(getComputedStyle(group.querySelector('.heading')!).position).toBe('sticky');
    }
  });

  it('reveals the full second line and reserves the heading when scrolling back up', () => {
    const { root, options, host, render, key } = mixedList();
    const list = root.querySelector('[role="listbox"]')!;
    vi.spyOn(list, 'clientHeight', 'get').mockReturnValue(90);
    // jsdom has no layout. Use the template heights and include both group headings.
    let top = 0;
    for (const element of list.querySelectorAll<HTMLElement>('.heading, [role="option"]')) {
      const height = parseFloat(getComputedStyle(element).height);
      vi.spyOn(element, 'offsetHeight', 'get').mockReturnValue(height);
      vi.spyOn(element, 'offsetTop', 'get').mockReturnValue(top);
      top += height;
    }
    host.selected.set('a');
    render();
    TestBed.tick();
    expect(list.scrollTop).toBe(36);
    options()[1].focus();
    key('ArrowDown');
    expect(list.scrollTop).toBe(108);
    key('ArrowUp');
    expect(list.scrollTop).toBe(36);
    key('Home');
    expect(list.scrollTop).toBe(0);
  });

  it('keeps scroll when equivalent items replace the list with the same selection', () => {
    const { host, root, render } = setup('a');
    TestBed.tick();
    const list = root.querySelector('[role=listbox]')!;
    list.scrollTop = 72;
    host.rows.set(structuredClone(items));
    render();
    TestBed.tick();
    expect(root.querySelector('[role=listbox]')).toBe(list);
    expect(list.scrollTop).toBe(72);
  });

  it('reveals a changed selection only when the reveal key changes', () => {
    const { host, root, render, options } = setup('a');
    host.revealKey.set('room');
    render();
    TestBed.tick();
    const list = root.querySelector('[role=listbox]')!;
    vi.spyOn(options()[2], 'offsetTop', 'get').mockReturnValue(36);
    list.scrollTop = 108;
    host.selected.set('b');
    render();
    TestBed.tick();
    expect(options()[2].getAttribute('aria-selected')).toBe('true');
    expect(list.scrollTop).toBe(108);
    host.revealKey.set('another-room');
    render();
    TestBed.tick();
    expect(list.scrollTop).toBe(36);
  });

  it('reveals the initial selection and reserves the sticky heading when moving back up', () => {
    // jsdom has no layout. Model two groups in a three-row viewport.
    vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(108);
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(36);
    vi.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return this.querySelector('span')?.title === '乙' ? 144 : 72;
    });
    const { root, options, key } = setup('b');
    TestBed.tick();
    const list = root.querySelector('[role="listbox"]')!;
    expect(list.scrollTop).toBe(72);
    options()[2].focus();
    key('ArrowUp');
    expect(list.scrollTop).toBe(36);
  });

  it('names the list and groups, preserving row order, full text, status and selection', () => {
    const { root, options, fixture } = setup('a');
    const list = root.querySelector('[role="listbox"]')!;
    expect(list.getAttribute('aria-label')).toBe('地點');
    const groups = Array.from(list.querySelectorAll('[role="group"]'));
    expect(groups.map((group) => group.getAttribute('aria-label'))).toEqual(['西區', '東區']);
    expect(groups.map((group) => group.querySelectorAll('[role="option"]').length)).toEqual([2, 1]);
    expect(options().map((row) => row.querySelector('span')!.title)).toEqual(['丙', '甲', '乙']);
    expect(options()[1].textContent).toContain('甲');
    expect(options()[1].querySelector('nz-tag')!.textContent).toContain('已停用');
    const tag: NzTagComponent = fixture.debugElement.query(
      By.directive(NzTagComponent),
    ).componentInstance;
    expect(tag.nzColor).toBe('warning');
    expect(options().map((row) => row.getAttribute('aria-selected'))).toEqual([
      'false',
      'true',
      'false',
    ]);
  });

  it('separates equal names by ID and keeps interleaved groups in page order', () => {
    const { host, root, render } = setup();
    host.rows.set([items[0], { ...items[2], group: { id: 'e', name: west.name } }, items[1]]);
    render();
    const groups = Array.from(root.querySelectorAll('[role="group"]'));
    expect(groups.map((group) => group.getAttribute('aria-label'))).toEqual([
      '西區',
      '西區',
      '西區',
    ]);
    expect(groups.map((group) => group.querySelector('span')!.title)).toEqual(['丙', '乙', '甲']);
  });

  it('omits headings and search when neither groups nor a search label are supplied', () => {
    const { host, root, render, options } = setup();
    host.rows.set(items.map(({ id, text }) => ({ id, text })));
    host.label.set(undefined);
    render();
    expect(root.querySelector('[role="group"], .heading, input')).toBeNull();
    expect(options().map((row) => row.textContent?.trim())).toEqual(['丙', '甲', '乙']);
  });

  it('leaves search and filter widths unset for the list grid to size', () => {
    const { root, input } = setup();
    expect(input.style.width).toBe('');
    expect(root.querySelector<HTMLElement>('[listFilters]')!.style.width).toBe('');
  });

  it('debounces from the last input and trims without filtering', () => {
    vi.useFakeTimers();
    const { host, type, options } = setup();
    type('甲');
    vi.advanceTimersByTime(200);
    type('  甲 乙  ');
    vi.advanceTimersByTime(299);
    expect(host.search).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(host.search.mock.calls).toEqual([['甲 乙']]);
    expect(options()).toHaveLength(3);
  });

  it('skips an initial search for whitespace or text cleared before the delay', () => {
    vi.useFakeTimers();
    const { host, type } = setup();
    type('   ');
    vi.advanceTimersByTime(300);
    expect(host.search).not.toHaveBeenCalled();
    type('甲');
    vi.advanceTimersByTime(200);
    type('');
    vi.advanceTimersByTime(300);
    expect(host.search).not.toHaveBeenCalled();
  });

  it('ignores Safari IME Enter with keyCode 229 after compositionend', () => {
    vi.useFakeTimers();
    const { host, input } = setup();
    input.value = '甲';
    input.dispatchEvent(new CompositionEvent('compositionend'));
    input.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', keyCode: 229, isComposing: false }),
    );
    expect(host.search).not.toHaveBeenCalled();
    vi.advanceTimersByTime(300);
    expect(host.search.mock.calls).toEqual([['甲']]);
  });

  it('submits trimmed text immediately on Enter and cancels the timer', () => {
    vi.useFakeTimers();
    const { host, input, type, key } = setup();
    type('  甲  ');
    key('Enter', input);
    expect(host.search.mock.calls).toEqual([['甲']]);
    vi.advanceTimersByTime(300);
    expect(host.search).toHaveBeenCalledTimes(1);
  });

  it('waits for compositionend before starting the search delay', () => {
    vi.useFakeTimers();
    const { host, input, type } = setup();
    type('甲');
    input.dispatchEvent(new CompositionEvent('compositionstart'));
    input.value = '甲ㄧ';
    input.dispatchEvent(new InputEvent('input', { isComposing: true }));
    vi.advanceTimersByTime(500);
    expect(host.search).not.toHaveBeenCalled();
    input.value = '甲乙';
    input.dispatchEvent(new CompositionEvent('compositionend'));
    vi.advanceTimersByTime(299);
    expect(host.search).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(host.search.mock.calls).toEqual([['甲乙']]);
  });

  it('skips duplicate trimmed searches after debounce but always submits on Enter', () => {
    vi.useFakeTimers();
    const { host, input, type, key } = setup();
    type('甲');
    vi.advanceTimersByTime(300);
    type('  甲 ');
    vi.advanceTimersByTime(300);
    expect(host.search.mock.calls).toEqual([['甲']]);
    key('Enter', input);
    expect(host.search.mock.calls).toEqual([['甲'], ['甲']]);
    type('乙');
    key('Enter', input);
    type('乙 ');
    vi.advanceTimersByTime(300);
    expect(host.search.mock.calls).toEqual([['甲'], ['甲'], ['乙']]);
  });

  it('keeps a partially visible row still between pointerdown and click', () => {
    const { root, host, options, render } = setup();
    const list = root.querySelector('[role="listbox"]')!;
    const row = options()[1];
    vi.spyOn(list, 'clientHeight', 'get').mockReturnValue(90);
    vi.spyOn(row, 'offsetTop', 'get').mockReturnValue(72);
    vi.spyOn(row, 'offsetHeight', 'get').mockReturnValue(36);
    row.dispatchEvent(new PointerEvent('pointerdown'));
    row.focus();
    render();
    expect(list.scrollTop).toBe(0);
    row.dispatchEvent(new PointerEvent('pointerup'));
    row.click();
    expect(host.select.mock.calls).toEqual([['a']]);
    row.blur();
    row.focus();
    expect(list.scrollTop).toBe(18);
  });

  it('keeps the focused ID as the only Tab stop when refreshed items move it', () => {
    const { host, options, stops, key, render } = setup('c');
    options()[0].focus();
    key('ArrowDown');
    host.rows.set(items.map((item) => ({ ...item })));
    render();
    expect(stops()).toEqual([options()[1]]);
    expect(document.activeElement).toBe(options()[1]);
    host.rows.set([items[2], items[0], items[1]]);
    render();
    TestBed.tick();
    expect(stops()).toEqual([options()[2]]);
    expect(document.activeElement).toBe(options()[2]);
    expect(host.select).not.toHaveBeenCalled();
  });

  it('restores focus when prepending an item replaces the section DOM', () => {
    const { host, options, stops, render } = setup('c');
    const old = options()[1];
    old.focus();
    // Chromium fires blur before Angular removes the section. jsdom does not.
    const blurred = vi.fn();
    old.addEventListener('blur', blurred);
    const remove = Element.prototype.remove;
    vi.spyOn(Element.prototype, 'remove').mockImplementation(function (this: Element) {
      if (document.activeElement === old && this.contains(old)) old.blur();
      remove.call(this);
    });
    host.rows.set([{ id: 'new', text: '新', group: west }, ...items]);
    render();
    TestBed.tick();
    expect(blurred).toHaveBeenCalledTimes(1);
    expect(old.isConnected).toBe(false);
    expect(document.activeElement).toBe(options()[2]);
    expect(stops()).toEqual([options()[2]]);
  });

  it('selects the clicked row by ID', () => {
    const { host, options, render } = setup();
    options()[1].click();
    render();
    expect(host.select.mock.calls).toEqual([['a']]);
    expect(options()[1].getAttribute('aria-selected')).toBe('true');
  });

  it.each([
    [null, 0],
    ['a', 1],
  ] as const)('has one Tab stop on entry and return for %s', (id, index) => {
    const { options, stops, key, input, render } = setup(id);
    const rows = options();
    expect(stops()).toEqual([rows[index]]);
    rows[index].focus();
    key('ArrowDown');
    expect(stops()).toEqual([rows[index + 1]]);
    expect(key('Tab').defaultPrevented).toBe(false);
    input.focus();
    render();
    expect(stops()).toEqual([rows[index]]);
  });

  it('moves focus alone with ArrowDown, ArrowUp, End and Home across group boundaries', () => {
    const { host, options, key } = setup('a');
    const rows = options();
    rows[1].focus();
    for (const [name, index] of [
      ['ArrowDown', 2],
      ['ArrowDown', 2],
      ['ArrowUp', 1],
      ['End', 2],
      ['Home', 0],
      ['ArrowUp', 0],
    ] as const) {
      expect(key(name).defaultPrevented).toBe(true);
      expect(document.activeElement).toBe(rows[index]);
      expect(rows[1].getAttribute('aria-selected')).toBe('true');
      expect(host.select).not.toHaveBeenCalled();
    }
  });

  it.each(['Enter', ' '])('selects the focused row with "%s"', (name) => {
    const { host, options, key } = setup();
    options()[0].focus();
    key('End');
    expect(key(name).defaultPrevented).toBe(true);
    expect(host.select.mock.calls).toEqual([['b']]);
    expect(options()[2].getAttribute('aria-selected')).toBe('true');
  });

  it('keeps a missing selection without selecting or notifying, then restores it', () => {
    const { host, render, options, stops } = setup('a');
    options()[1].focus();
    host.rows.set([items[2], items[0]]);
    render();
    expect(options().map((row) => row.getAttribute('aria-selected'))).toEqual(['false', 'false']);
    expect(stops()).toEqual([options()[0]]);
    host.rows.set(items);
    render();
    expect(options()[1].getAttribute('aria-selected')).toBe('true');
    expect(host.select).not.toHaveBeenCalled();
  });

  it('keeps unfinished search text and usable filters through loading, empty and error', () => {
    vi.useFakeTimers();
    const { root, host, input, type, render } = setup();
    const button = root.querySelector('button')!;
    expect(input.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    type('  甲');
    function check(text: string, suffix: string) {
      render();
      expect(root.querySelector('app-view-state')!.textContent).toContain(text);
      expect(root.querySelector('[role="listbox"]')).toBeNull();
      expect(root.querySelector('input')).toBe(input);
      expect(input.value).toBe('  甲' + suffix);
      expect(input.disabled).toBe(false);
      type(input.value + '乙');
      expect(root.querySelector('button')).toBe(button);
      button.click();
    }
    host.loading.set(true);
    check('讀取地點中', '');
    host.loading.set(false);
    host.rows.set([]);
    check('沒有符合條件的地點', '乙');
    host.error.set('無法讀取地點');
    check('無法讀取地點', '乙乙');
    vi.advanceTimersByTime(300);
    expect(host.search.mock.calls).toEqual([['甲乙乙乙']]);
    expect(host.filter).toHaveBeenCalledTimes(3);
    host.error.set(undefined);
    host.rows.set(items);
    render();
    expect(root.querySelector('input')!.value).toBe('  甲乙乙乙');
  });
});
