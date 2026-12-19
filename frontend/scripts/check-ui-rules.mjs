// Checks the UI project rules that ESLint cannot see: CSS content, where
// pages and style files live, and screen copy. The rules themselves are in
// .claude/skills/stds-ui-layout/SKILL.md ("Project rules"); eslint.config.js
// checks the TypeScript and template ones.
//
// Prints `path:line: message` for each violation and exits 1; prints nothing
// and exits 0 when clean. Run from anywhere: `node scripts/check-ui-rules.mjs`.

import { readdirSync, readFileSync, existsSync } from 'node:fs';
import { join, relative, sep } from 'node:path';

const root = join(import.meta.dirname, '..');
const app = 'src/app';
const violations = [];

function report(file, line, message) {
  violations.push(`${file}:${line}: ${message}`);
}

// Every file under dir as a root-relative path with `/` separators, without
// generated code (src/app/api/generated is orval's output, not hand-written).
function files(dir) {
  const abs = join(root, dir);
  if (!existsSync(abs)) {
    return [];
  }
  return readdirSync(abs, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(root, join(entry.parentPath, entry.name)).split(sep).join('/'))
    .filter((path) => !path.includes('/generated/'));
}

function read(path) {
  return readFileSync(join(root, path), 'utf8');
}

// Calls check(line) for each line; reports the message it returns, if any.
function eachLine(path, check) {
  read(path)
    .split('\n')
    .forEach((line, i) => {
      const message = check(line);
      if (message) {
        report(path, i + 1, message);
      }
    });
}

const isStyleFile = (path) => /\.(css|scss|less)$/.test(path);
const isSpec = (path) => path.endsWith('.spec.ts');

// Rule 3: no style files in pages or layout.
function noStyleFilesOutsideTemplates() {
  for (const path of [...files(`${app}/pages`), ...files(`${app}/layout`)]) {
    if (isStyleFile(path)) {
      report(
        path,
        1,
        'Pages and layout carry no CSS. Move the layout into a template under src/app/templates/.',
      );
    }
  }
}

// Rules 2 and 4: template CSS does layout only. src/theme.less is the one
// file that sets colours, so it is not checked (it is outside src/app).
const cssBans = [
  [
    /#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch)\(/,
    'No colour values in CSS. Use a --stds-* variable from src/theme.less (ask the reviewer before adding one).',
  ],
  [
    /::ng-deep/,
    'No ::ng-deep. Do not restyle ng-zorro components; use their inputs or ask the reviewer.',
  ],
  [
    /\.ant-/,
    'No .ant-* selectors. Do not restyle ng-zorro components; use their inputs or ask the reviewer.',
  ],
  [/!important/, 'No !important. Template CSS does layout only; fix the selector instead.'],
];

function cssLayoutOnly() {
  for (const path of [...files(app).filter(isStyleFile), 'src/styles.css']) {
    eachLine(path, (line) => cssBans.find(([pattern]) => pattern.test(line))?.[1]);
  }
}

// Rule 2: no global CSS. src/styles.css may hold comments only.
function noGlobalStyles() {
  const path = 'src/styles.css';
  const text = read(path);
  if (text.replace(/\/\*[\s\S]*?\*\//g, '').trim() !== '') {
    report(
      path,
      1,
      'No global CSS in src/styles.css. Put layout in a template under src/app/templates/; colours in src/theme.less.',
    );
  }
}

// Scan source text, including inline templates, comments and specs.
function noColourCodes() {
  const colour = /#[0-9a-f]{3,8}\b|\b(?:rgba?|hsla?|hwb|(?:ok)?l(?:ab|ch)|color)\(/i;
  for (const path of files(app).filter((p) => /\.(ts|html)$/.test(p))) {
    eachLine(path, (line) =>
      colour.test(line)
        ? 'Use a --stds-* variable from src/theme.less or an ng-zorro status name.'
        : undefined,
    );
  }
}

// Rule 2: no colour values in templates' colour inputs (nzColor="#...").
function noColourInputs() {
  for (const path of files(app).filter((p) => p.endsWith('.html'))) {
    eachLine(path, (line) =>
      /nzColor="#|\[nzColor\]="'#/.test(line)
        ? 'No colour values in templates. Use one of the five status names: success, warning, error, processing, default.'
        : undefined,
    );
  }
}

// Rule 5: pages live in src/app/pages/ and are routed from there.
function pagesInPagesDir() {
  for (const path of files(app).filter((p) => p.endsWith('-page.ts') && !isSpec(p))) {
    if (!path.startsWith(`${app}/pages/`)) {
      report(
        path,
        1,
        'A *-page.ts belongs under src/app/pages/. Move it there, or rename it if it is not a page.',
      );
    }
  }
}

function routesLoadPages() {
  const path = `${app}/app.routes.ts`;
  eachLine(path, (line) => {
    const target = /import\('([^']+)'\)/.exec(line)?.[1];
    return target && !target.startsWith('./pages/')
      ? `Routes load only pages: point loadComponent at a *-page.ts under ./pages/, not ${target}.`
      : undefined;
  });
}

// Rule 5: a page's body is made of templates, starting with app-page-frame.
// Decided exceptions: login and pending sit outside the shell and show one
// full-screen nz-result each, so they have no page header or body to frame.
const unframedPages = new Set([
  `${app}/pages/login/login-page.html`,
  `${app}/pages/pending/pending-page.html`,
]);

// The elements a template has at its top level, or null if text or a control
// flow block (@if, @for) sits there. Quoted attribute values may hold `>`.
const voidElements = new Set(['area', 'br', 'col', 'embed', 'hr', 'img', 'input', 'source', 'wbr']);

function topLevelElements(html) {
  const tag = /<(\/?)([a-zA-Z][\w-]*)(?:[^>"']|"[^"]*"|'[^']*')*?(\/?)>/g;
  const names = [];
  let depth = 0;
  let last = 0;
  for (const match of html.matchAll(tag)) {
    const [text, closing, name, selfClosing] = match;
    const index = match.index;
    if (depth === 0 && html.slice(last, index).trim() !== '') {
      return null;
    }
    last = index + text.length;
    if (closing) {
      depth--;
    } else {
      if (depth === 0) {
        names.push(name);
      }
      if (!selfClosing && !voidElements.has(name)) {
        depth++;
      }
    }
  }
  return html.slice(last).trim() === '' ? names : null;
}

// Outermost: app-page-frame. Besides it, only <ng-template> definitions the
// page refers to (they render nothing where they stand).
function pagesUsePageFrame() {
  for (const ts of files(`${app}/pages`).filter((p) => p.endsWith('-page.ts') && !isSpec(p))) {
    const html = ts.replace(/\.ts$/, '.html');
    if (!existsSync(join(root, html))) {
      report(
        ts,
        1,
        `Keep the page's template in ${html.split('/').pop()} (templateUrl) so its frame can be checked.`,
      );
      continue;
    }
    if (unframedPages.has(html)) {
      continue;
    }
    const names = topLevelElements(read(html).replace(/<!--[\s\S]*?-->/g, ''));
    if (names?.[0] !== 'app-page-frame' || names.slice(1).some((n) => n !== 'ng-template')) {
      report(
        html,
        1,
        'Wrap the whole page in <app-page-frame> (src/app/templates/page-frame) and build its body from templates; only <ng-template> may sit beside it.',
      );
    }
  }
}

// zh-TW copy (references/zh-tw-copy.md): no full-width exclamation marks,
// mainland terms or emoji in screen text.
// Mainland term, then the Taiwanese wording to use instead.
const taiwanTerms = (
  '默认:預設 默認:預設 保存:儲存 信息:資訊或訊息 用戶:使用者 加載:載入 刷新:重新整理 搜索:搜尋 ' +
  '菜單:選單 賬號:帳號 登錄:登入 設置:設定 創建:建立或新增 字段:欄位 激活:啟用 獲取:取得'
)
  .split(' ')
  .map((pair) => pair.split(':'));
const emoji = /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}]/u;

function screenCopy() {
  for (const path of files(app).filter((p) => /\.(html|ts)$/.test(p) && !isSpec(p))) {
    eachLine(path, (line) => {
      if (line.includes('！')) {
        return 'No exclamation marks in screen text. End the sentence with 。 instead of ！.';
      }
      const term = taiwanTerms.find(([mainland]) => line.includes(mainland));
      if (term) {
        return `Use Taiwanese wording: ${term[1]} instead of ${term[0]}.`;
      }
      return emoji.test(line)
        ? 'No emoji in screen text. Say it in words, or use an nz-icon the screen needs.'
        : undefined;
    });
  }
}

noStyleFilesOutsideTemplates();
cssLayoutOnly();
noGlobalStyles();
noColourCodes();
noColourInputs();
pagesInPagesDir();
routesLoadPages();
pagesUsePageFrame();
screenCopy();

if (violations.length > 0) {
  console.log(violations.join('\n'));
  process.exit(1);
}
