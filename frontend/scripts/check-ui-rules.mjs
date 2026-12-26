// Checks the UI project rules that ESLint cannot see: CSS content, where
// pages and style files live, and screen copy. The rules themselves are in
// .claude/skills/stds-ui-layout/SKILL.md ("Project rules"); eslint.config.js
// checks the TypeScript and template ones.
//
// Prints `path:line: message` for each violation and exits 1; prints nothing
// and exits 0 when clean. Run from anywhere: `node scripts/check-ui-rules.mjs`.

import { HtmlParser, RecursiveVisitor } from '@angular/compiler';
import angular from 'angular-eslint';
import ts from 'typescript';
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

// Mask only non-colour spans, preserving line numbers and neighbouring values.
function templateSource(source) {
  const chars = source.split('');
  function mask(span) {
    for (let i = span.start.offset; i < span.end.offset; i++) {
      if (chars[i] !== '\n') chars[i] = ' ';
    }
  }
  class TemplateVisitor extends RecursiveVisitor {
    visitComment(node) {
      mask(node.sourceSpan);
    }
    visitStartTagComment(node) {
      mask(node.sourceSpan);
    }
    visitAttribute(node) {
      if (node.name.startsWith('#')) mask(node.keySpan);
    }
    visitText(node) {
      // A decimal reference in visible text is a document number. Keep
      // interpolations and style content, where it could be a colour.
      for (const token of node.tokens) {
        const span = token.sourceSpan;
        if (span.toString().startsWith('{{')) continue;
        for (const match of span.toString().matchAll(/#\d+\b/g)) {
          chars[span.start.offset + match.index] = ' ';
        }
      }
    }
    visitElement(node, context) {
      if (node.name !== 'style') super.visitElement(node, context);
    }
  }
  const visitor = new TemplateVisitor();
  for (const node of new HtmlParser().parse(source, '').rootNodes) node.visit(visitor);
  return chars.join('').replace(/&#\d+;/g, ' ');
}

// Only string contents can carry CSS values in TypeScript. Walking the AST
// keeps private names, comments and method calls out of the colour check.
function visitStrings(path, source, check) {
  const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, true);
  function visit(node) {
    if (ts.isStringLiteralLike(node) || ts.isTemplateLiteralToken(node)) {
      const start = node.getStart(file);
      const line = file.getLineAndCharacterOfPosition(start).line + 1;
      const property = node.parent;
      const inline = ts.isPropertyAssignment(property) && property.name.text === 'template';
      const value = source.slice(start + 1, node.end - 1);
      check(inline ? templateSource(value) : value, line, node, inline);
    }
    ts.forEachChild(node, visit);
  }
  visit(file);
}

// Rule 2: CSS hex (including URL-encoded hashes) and colour functions.
// Require a colour space for color() to distinguish Angular signal calls.
const colour =
  /(?:#|%23)(?:[a-f\d]{3,4}|[a-f\d]{6}|[a-f\d]{8})\b|\b(?:rgba?|hsla?|hwb|(?:ok)?l(?:ab|ch)|color-mix|device-cmyk)\(|\bcolor\(\s*(?:srgb(?:-linear)?|display-p3(?:-linear)?|a98-rgb|prophoto-rgb|rec2020|xyz(?:-d(?:50|65))?|--[\w-]+)\s/gi;

function noColourCodes() {
  for (const path of files(app).filter((p) => /\.(ts|html)$/.test(p))) {
    const source = read(path);
    function check(value, line) {
      for (const match of value.matchAll(colour)) {
        report(
          path,
          line + value.slice(0, match.index).split('\n').length - 1,
          'Use a --stds-* variable from src/theme.less or an ng-zorro status name.',
        );
      }
    }
    if (path.endsWith('.ts')) {
      visitStrings(path, source, check);
    } else {
      const template = templateSource(source);
      check(template, 1);
      // Preserve the existing restriction on hash-prefixed nzColor inputs.
      template.split('\n').forEach((line, i) => {
        if (/nzColor="#|\[nzColor\]="'#/.test(line)) {
          report(
            path,
            i + 1,
            'No colour values in templates. Use one of the five status names: success, warning, error, processing, default.',
          );
        }
      });
    }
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

function checkShotRoutes(path, development) {
  const file = ts.createSourceFile(path, read(path), ts.ScriptTarget.Latest);
  const allowed = development ? ['@angular/router', './core/auth-guard'] : [];
  let emptyRoutes = false;
  function visit(node) {
    const line = file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1;
    if (ts.isImportDeclaration(node) && !node.importClause?.isTypeOnly) {
      if (!allowed.includes(node.moduleSpecifier.text)) {
        report(path, line, 'Disallowed static import in shot routes.');
      }
    }
    if (ts.isImportEqualsDeclaration(node) && !node.isTypeOnly) {
      report(path, line, 'Disallowed static import in shot routes.');
    }
    if (ts.isVariableDeclaration(node) && node.name.getText(file) === 'shotRoutes') {
      const value = node.initializer;
      emptyRoutes = value && ts.isArrayLiteralExpression(value) && value.elements.length === 0;
    }
    if (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword) {
      const arg = node.arguments[0];
      const target = arg && ts.isStringLiteralLike(arg) ? arg.text : '';
      if (!development) {
        report(path, line, 'Production shot routes must not load any modules.');
      } else if (
        !target.startsWith('../../e2e/ui-shots/') ||
        target.includes('\\') ||
        target.split('/').slice(2).includes('..')
      ) {
        report(path, line, 'Development shot routes load only from ../../e2e/ui-shots/.');
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(file);
  if (!development && !emptyRoutes) {
    report(path, 1, 'Production shotRoutes must be declared as an empty array.');
  }
}

function routesLoadPages() {
  checkShotRoutes(`${app}/shot-routes.ts`, false);
  checkShotRoutes(`${app}/shot-routes.development.ts`, true);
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

// Angular separates visible text, static attributes and literals inside
// bindings (including interpolations and control flow) from comments.
function visitTemplateText(path, source, firstLine, check) {
  const { ast, visitorKeys } = angular.templateParser.parseForESLint(source, {
    filePath: path,
    suppressParseErrors: true,
  });
  function visit(node) {
    if (!node) return;
    if (
      ['Text', 'TextAttribute', 'LiteralPrimitive'].includes(node.type) &&
      typeof node.value === 'string'
    ) {
      check(node.value, firstLine + node.loc.start.line - 1);
    }
    if (node.type === 'TemplateLiteral' && node.expressions.length === 0) {
      check(node.elements[0].text, firstLine + node.loc.start.line - 1);
    }
    for (const key of visitorKeys[node.type] ?? []) {
      const child = node[key];
      if (Array.isArray(child)) child.forEach(visit);
      else visit(child);
    }
  }
  visit(ast);
}

function noDuplicateText() {
  const shared = `${app}/core/shared-text.ts`;
  const labels = new Set();
  visitStrings(shared, read(shared), (_, line, node) => {
    if (!ts.isStringLiteralLike(node)) return;
    if (labels.has(node.text)) report(shared, line, `Duplicate shared text: ${node.text}`);
    labels.add(node.text);
  });

  for (const path of files(app)) {
    if (path === shared || /\.(spec|test)\.(html|ts)$/.test(path)) continue;
    function check(value, line) {
      const label = value.trim().replace(/ \| STDS$/, '');
      if (labels.has(label)) {
        report(path, line, `Use core/shared-text.ts for ${label}.`);
      }
    }
    if (path.endsWith('.html')) {
      visitTemplateText(path, read(path), 1, check);
    } else if (path.endsWith('.ts')) {
      visitStrings(path, read(path), (_, line, node, inline) => {
        if (ts.isTemplateHead(node)) {
          const property = node.parent.parent;
          if (ts.isPropertyAssignment(property) && property.name.text === 'template') {
            // Keep dynamic text attached to its neighbours and preserve line numbers.
            const file = node.getSourceFile();
            let html = node.text;
            for (const span of node.parent.templateSpans) {
              const start = file.getLineAndCharacterOfPosition(span.getFullStart()).line;
              const end = file.getLineAndCharacterOfPosition(span.literal.getStart()).line;
              const newlines = end - start;
              html += '__dynamic__' + '\n'.repeat(newlines) + span.literal.text;
            }
            visitTemplateText(path, html, line, check);
          }
        }
        // A fragment of an interpolated sentence is not a whole label.
        if (!ts.isStringLiteralLike(node)) return;
        if (inline) visitTemplateText(path, node.text, line, check);
        else check(node.text, line);
      });
    }
  }
}

// zh-TW copy (references/zh-tw-copy.md): no full-width exclamation marks,
// mainland terms or emoji in screen text.
// Mainland term, then the Taiwanese wording to use instead.
const taiwanTerms = (
  '默认:預設 默認:預設 保存:儲存 信息:資訊或訊息 用戶:使用者 加載:載入 刷新:重新整理 搜索:搜尋 ' +
  '菜單:選單 賬號:帳號 登錄:登入 設置:設定 創建:建立或新增 字段:欄位 激活:啟用 獲取:取得 錶:表 你:您'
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
pagesInPagesDir();
routesLoadPages();
pagesUsePageFrame();
screenCopy();
noDuplicateText();

if (violations.length > 0) {
  console.log(violations.join('\n'));
  process.exit(1);
}
