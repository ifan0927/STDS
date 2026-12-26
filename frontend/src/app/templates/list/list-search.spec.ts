import { TestBed } from '@angular/core/testing';

import { ListSearch } from './list-search';

describe('ListSearch', () => {
  function render(value = '') {
    const fixture = TestBed.createComponent(ListSearch);
    fixture.componentRef.setInput('placeholder', '名稱');
    fixture.componentRef.setInput('value', value);
    fixture.componentRef.setInput('searchMaxLength', 100);
    const searched = vi.fn();
    const cleared = vi.fn();
    fixture.componentInstance.searched.subscribe(searched);
    fixture.componentInstance.cleared.subscribe(cleared);
    fixture.detectChanges();

    const root: HTMLElement = fixture.nativeElement;
    const field = root.querySelector('input')!;
    function click(text: string) {
      const button = [...root.querySelectorAll('button')].find(
        (b) => b.textContent.trim() === text,
      );
      if (!button) throw new Error(`Missing button: ${text}`);
      button.click();
    }
    return { field, click, searched, cleared };
  }

  it('submits trimmed text on Enter', () => {
    const { field, searched } = render();
    field.value = '  王 小明  ';
    field.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter' }));
    expect(searched).toHaveBeenCalledExactlyOnceWith('王 小明');
  });

  it('submits trimmed text on clicking search', () => {
    const { field, click, searched } = render();
    field.value = '  冷氣  ';
    click('搜尋');
    expect(searched).toHaveBeenCalledExactlyOnceWith('冷氣');
  });

  it('clears an unsubmitted draft and asks the page to reset without searching', () => {
    const { field, click, searched, cleared } = render();
    field.value = '尚未搜尋';
    click('清除');
    expect(field.value).toBe('');
    expect(cleared).toHaveBeenCalledTimes(1);
    expect(searched).not.toHaveBeenCalled();
  });
});
