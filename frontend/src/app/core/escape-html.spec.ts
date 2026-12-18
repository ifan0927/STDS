import { escapeHtml } from './escape-html';

describe('escapeHtml', () => {
  it('writes markup and entities as text', () => {
    expect(escapeHtml(`<b>Amy</b> &amp; 王 "O'Neil"`)).toBe(
      '&lt;b&gt;Amy&lt;/b&gt; &amp;amp; 王 &quot;O&#39;Neil&quot;',
    );
  });

  it('shows exactly the text once the browser reads it as HTML', () => {
    const text = `<b>Amy</b> &amp; 王 <img src=x onerror="alert(1)">`;
    const element = document.createElement('div');
    element.innerHTML = escapeHtml(text);
    expect(element.textContent).toBe(text);
    expect(element.children).toHaveLength(0);
  });

  it('leaves plain text as it is', () => {
    expect(escapeHtml('已停用 王小明')).toBe('已停用 王小明');
  });
});
