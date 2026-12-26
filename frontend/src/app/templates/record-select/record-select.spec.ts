import { Component, signal, viewChild } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { NzSelectComponent } from 'ng-zorro-antd/select';
import { of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { RecordOption, RecordResults, RecordSearch, RecordSelect } from './record-select';

const first = { id: 'a', primary: '王小明', secondary: '個人・0912-345-678' };
const second = { id: 'b', primary: '王小明', secondary: '個人・02-2345-6789' };
const current = { id: 'c', primary: '陳小華', secondary: '個人・03-123-4567' };
const page = (...items: RecordOption[]): RecordResults => ({ items, hasMore: false });

@Component({
  imports: [ReactiveFormsModule, RecordSelect],
  template: `
    <app-record-select
      fieldId="landlord"
      placeholder="輸入名稱或電話搜尋"
      [formControl]="control"
      [current]="existing()"
      [allowClear]="clearable()"
      [search]="search"
    >
      @if (showLink()) {
        <a href="#create" (click)="follow($event)">新增客戶</a>
      }
    </app-record-select>
  `,
})
class Host {
  readonly control = new FormControl<string | null>(null);
  readonly existing = signal<RecordOption | null>(null);
  readonly showLink = signal(false);
  readonly follow = vi.fn((event: MouseEvent) => event.preventDefault());
  readonly clearable = signal(false);
  readonly search = vi.fn<RecordSearch>(() => of(page(first, second)));
  readonly field = viewChild.required(RecordSelect);
}

function setup(edit = false) {
  // RxJS timer uses setInterval. Keep jsdom's frame scheduler on real time:
  // discarding its pending timeout would stall later dialogs in this worker.
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  if (edit) {
    host.control.setValue(current.id);
    host.existing.set(current);
  }
  fixture.detectChanges();
  const select: NzSelectComponent = fixture.debugElement.query(
    By.directive(NzSelectComponent),
  ).componentInstance;
  const root: HTMLElement = fixture.nativeElement;
  const input = root.querySelector<HTMLInputElement>('#landlord')!;
  const render = () => fixture.detectChanges();
  function key(key: string, keyCode: number) {
    input.dispatchEvent(
      new KeyboardEvent('keydown', { key, keyCode, bubbles: true, cancelable: true }),
    );
    render();
  }
  return {
    ...host,
    select,
    input,
    render,
    key,
    open: () => {
      key('ArrowDown', 40);
      // ng-zorro scrolls the viewport on the next timeout. jsdom lacks scrollTo.
      const viewport = document.querySelector<HTMLElement>('cdk-virtual-scroll-viewport');
      if (viewport) viewport.scrollTo ??= vi.fn();
    },
    placeholder: () => root.querySelector('.ant-select-selection-placeholder')?.textContent?.trim(),
    link: () => document.querySelector<HTMLAnchorElement>('.ant-select-dropdown a'),
    label: () => root.querySelector('.ant-select-selection-item')?.textContent?.trim(),
    dropdown: () => document.querySelector('.ant-select-dropdown')?.textContent,
    visibility(state: DocumentVisibilityState) {
      const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state);
      try {
        document.dispatchEvent(new Event('visibilitychange'));
        render();
      } finally {
        visibility.mockRestore();
      }
    },
    type(value: string) {
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      render();
    },
    tick(ms = 300) {
      vi.advanceTimersByTime(ms);
      render();
    },
  };
}

afterEach(() => vi.useRealTimers());

describe('RecordSelect', () => {
  it('replaces the placeholder with the selected label and keeps the search icon', () => {
    const field = setup();
    const arrow = field.input.closest('nz-select')!.querySelector('.ant-select-arrow')!;
    expect(arrow.querySelector('.anticon-search')).toBeTruthy();
    expect(field.placeholder()).toBe('輸入名稱或電話搜尋');
    field.open();
    field.key('Enter', 13);
    expect(field.placeholder()).toBeUndefined();
    expect(field.label()).toBe(first.primary);
    expect(arrow.querySelector('.anticon-search')).toBeTruthy();
  });

  it('shows projected content only after a successful search with no matches', () => {
    const field = setup();
    field.showLink.set(true);
    const request = new Subject<RecordResults>();
    field.search
      .mockReturnValueOnce(request)
      .mockReturnValueOnce(of(page()))
      .mockReturnValueOnce(of(page()));
    field.open();
    expect(field.dropdown()).toContain('搜尋中');
    expect(field.link()).toBeNull();
    request.error(new Error());
    field.render();
    expect(field.dropdown()).toContain('搜尋失敗');
    expect(field.link()).toBeNull();

    field.type('林');
    field.tick();
    expect(field.dropdown()).toMatch(/沒有符合的資料\s*新增客戶/);
    expect(field.link()).not.toBeNull();
    field.type('林文');
    expect(field.dropdown()).toContain('搜尋中');
    expect(field.link()).toBeNull();
    field.tick();
    expect(field.dropdown()).toContain('沒有符合的資料');
    expect(field.link()).not.toBeNull();
    field.type('王');
    expect(field.link()).toBeNull();
    field.tick();
    expect(field.select.listOfContainerItem).toHaveLength(2);
    expect(field.link()).toBeNull();
  });

  it('allows a mouse click on the empty result link without clearing the selection', () => {
    const field = setup(true);
    field.showLink.set(true);
    field.clearable.set(true);
    field.search.mockReturnValue(of(page()));
    field.field().focus();
    field.open();
    field.type('林');
    field.tick();
    const link = field.link()!;
    for (const type of ['mousedown', 'mouseup', 'click']) {
      link.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }));
      field.render();
    }
    expect(field.follow).toHaveBeenCalledOnce();
    expect(field.control.value).toBe(current.id);
    field.key('Escape', 27);
    expect(field.control.value).toBe(current.id);
    expect(field.label()).toBe(current.primary);
  });

  it('requests the first 20 immediately and caps oversized results with a hint', () => {
    const field = setup();
    const items = Array.from({ length: 21 }, (_, i) => ({ ...first, id: String(i) }));
    field.search.mockReturnValue(of(page(...items)));
    expect(field.search).not.toHaveBeenCalled();
    field.open();
    expect(field.search).toHaveBeenCalledExactlyOnceWith('', 20);
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual(
      items.slice(0, 20).map((item) => item.id),
    );
    expect(field.dropdown()).toContain('僅顯示前 20 筆，請輸入更完整的關鍵字');
  });

  it('shows the hint for a server page with more matches', () => {
    const field = setup();
    field.search.mockReturnValue(of({ items: [first], hasMore: true }));
    field.open();
    expect(field.dropdown()).toContain('僅顯示前 20 筆，請輸入更完整的關鍵字');
  });

  it('refreshes the open search immediately on return without changing the input or ID', async () => {
    const field = setup(true);
    field.search.mockReturnValue(of(page()));
    field.open();
    // jsdom lacks the scrollTo method used by the empty virtual viewport on open.
    document.querySelector<HTMLElement>('cdk-virtual-scroll-viewport')!.scrollTo = vi.fn();
    await vi.advanceTimersByTimeAsync(50);
    field.render();
    field.type('王');
    field.tick();
    expect(field.dropdown()).toContain('沒有符合的資料');
    expect(field.input.value).toBe('王');
    field.search.mockClear();
    field.search.mockReturnValue(of(page(first)));

    field.visibility('hidden');
    expect(field.search).not.toHaveBeenCalled();
    field.visibility('visible');
    expect(field.search).toHaveBeenCalledExactlyOnceWith('王', 20);
    await vi.advanceTimersByTimeAsync(300);
    field.render();
    expect(field.search).toHaveBeenCalledOnce();
    expect(field.select.nzOpen).toBe(true);
    expect(field.input.value).toBe('王');
    expect(field.control.value).toBe(current.id);
    expect(field.dropdown()).toContain(first.secondary);
  });

  it('refreshes an empty query on return only while open', () => {
    const field = setup();
    field.open();
    field.search.mockClear();
    field.visibility('hidden');
    field.visibility('visible');
    expect(field.search).toHaveBeenCalledExactlyOnceWith('', 20);

    field.key('Escape', 27);
    field.search.mockClear();
    field.visibility('hidden');
    field.visibility('visible');
    expect(field.search).not.toHaveBeenCalled();
  });

  it('keeps only the latest result across typing and tab returns', () => {
    const field = setup();
    const initial = new Subject<RecordResults>();
    const refresh = new Subject<RecordResults>();
    field.search.mockReturnValueOnce(initial).mockReturnValueOnce(of(page(first)));
    field.open();
    field.type('王');
    field.visibility('hidden');
    field.visibility('visible');
    expect(field.search).toHaveBeenLastCalledWith('王', 20);
    initial.next(page(current));
    field.tick();
    expect(field.search).toHaveBeenCalledTimes(2);
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual([first.id]);

    field.search.mockReturnValueOnce(refresh).mockReturnValueOnce(of(page(second)));
    field.visibility('hidden');
    field.visibility('visible');
    field.type('王小');
    field.tick();
    refresh.next(page(first));
    field.render();
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual([second.id]);
  });

  it('waits for a pause and ignores older responses during and after the delay', () => {
    const field = setup();
    const initial = new Subject<RecordResults>();
    const slow = new Subject<RecordResults>();
    field.search
      .mockReturnValueOnce(initial)
      .mockReturnValueOnce(slow)
      .mockReturnValueOnce(of(page(second)));
    field.open();
    expect(field.dropdown()).toContain('搜尋中');
    field.type('王');
    field.tick(200);
    field.type('王小');
    initial.next(page(current));
    field.tick(299);
    expect(field.search).toHaveBeenCalledOnce();
    expect(field.select.listOfContainerItem).toHaveLength(0);
    field.tick(1);
    expect(field.search).toHaveBeenLastCalledWith('王小', 20);
    field.type('王小明');
    field.tick();
    expect(field.search).toHaveBeenLastCalledWith('王小明', 20);
    slow.next(page(first));
    field.render();
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual([second.id]);
  });

  it('focuses, searches and selects by keyboard, keeping only the primary label', async () => {
    const field = setup();
    field.field().focus();
    expect(document.activeElement).toBe(field.input);
    field.open();
    field.type('王');
    field.tick();
    await vi.advanceTimersByTimeAsync(50);
    field.render();
    expect(field.dropdown()).not.toContain('僅顯示前 20 筆');
    expect(field.dropdown()).toContain(first.primary);
    expect(field.dropdown()).toContain(first.secondary);
    expect(field.dropdown()).toContain(second.secondary);
    field.key('ArrowDown', 40);
    field.key('Enter', 13);
    expect(field.control.value).toBe(second.id);
    expect(field.label()).toBe(second.primary);
    field.search.mockReturnValue(of(page()));
    field.open();
    expect(field.label()).toBe(second.primary);
    expect(field.dropdown()).toContain('沒有符合的資料');
  });

  it('keeps the edit label outside the results and resets it with the form', () => {
    const field = setup(true);
    expect(field.label()).toBe(current.primary);
    field.open();
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual(['a', 'b']);
    expect(field.label()).toBe(current.primary);
    field.control.reset();
    field.render();
    expect(field.label()).toBeUndefined();
  });

  it('keeps a newly selected name over an older edit label when the next page omits it', () => {
    const field = setup(true);
    const renamed = { ...current, primary: '陳華' };
    field.open();
    field.key('Enter', 13);
    expect(field.control.value).toBe(first.id);

    field.search.mockReturnValueOnce(of(page(renamed)));
    field.open();
    field.key('Enter', 13);
    expect(field.control.value).toBe(current.id);
    expect(field.label()).toBe(renamed.primary);

    field.open();
    expect(field.select.listOfContainerItem.map((item) => item.nzValue)).toEqual(['a', 'b']);
    expect(field.label()).toBe(renamed.primary);
  });

  it('only clears when allowed and the search input is empty', () => {
    const field = setup(true);
    field.key('Backspace', 8);
    expect(field.control.value).toBe(current.id);
    field.clearable.set(true);
    field.render();
    field.type('王');
    field.key('Backspace', 8);
    expect(field.control.value).toBe(current.id);
    field.type('');
    field.key('Backspace', 8);
    expect(field.control.value).toBeNull();
    expect(field.control.dirty).toBe(true);
    expect(field.label()).toBeUndefined();
    expect(field.placeholder()).toBe('輸入名稱或電話搜尋');
  });

  it('retains the selection after failure and retries on input', () => {
    const field = setup(true);
    const request = new Subject<RecordResults>();
    field.search.mockReturnValueOnce(request);
    field.open();
    request.error(new Error());
    field.render();
    expect(field.dropdown()).toContain('搜尋失敗，請重新輸入');
    expect(field.control.value).toBe(current.id);
    expect(field.label()).toBe(current.primary);
    field.type('王');
    field.tick();
    expect(field.search).toHaveBeenLastCalledWith('王', 20);
    expect(field.select.listOfContainerItem).toHaveLength(2);
    expect(field.dropdown()).not.toContain('搜尋失敗');
  });

  it('locks the field without losing its label and allows reopening after unlock', async () => {
    const field = setup(true);
    field.clearable.set(true);
    field.control.disable({ emitEvent: false });
    field.render();
    await vi.advanceTimersByTimeAsync(50);
    field.render();
    expect(field.input.disabled).toBe(true);
    field.open();
    field.key('Delete', 46);
    expect(field.search).not.toHaveBeenCalled();
    expect(field.control.value).toBe(current.id);
    expect(field.label()).toBe(current.primary);
    field.control.enable({ emitEvent: false });
    field.render();
    field.open();
    expect(field.search).toHaveBeenCalledOnce();
  });
});
