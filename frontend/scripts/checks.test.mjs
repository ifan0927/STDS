import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test from 'node:test';

const css = 'src/app/templates/sample.css';
const html = 'src/app/templates/sample.html';
const page = 'src/app/pages/sample-page';
const routes = 'src/app/app.routes.ts';
const productionShots = 'src/app/shot-routes.ts';
const developmentShots = 'src/app/shot-routes.development.ts';
const hostImport = "import('../../e2e/ui-shots/form-with-result-host')";
const emptyRoutes = 'export const shotRoutes = [];';
const staticImportError = 'Disallowed static import in shot routes.';
const shared = 'src/app/core/shared-text.ts';
const sample = 'src/app/sample.ts';
const duplicate = 'Use core/shared-text.ts for ';
const ui = [
  ['button text', html, '<button> 停用 </button>', duplicate + '停用.'],
  ['page title', html, '<header title="測試頁"></header>', duplicate + '測試頁.'],
  ['binding', html, `<p [title]="ok ? '測試頁' : other"></p>`, duplicate + '測試頁.'],
  ['interpolation', html, "{{ '停用' }}", duplicate + '停用.'],
  ['Angular template literal', html, '<p>{{ `停用` }}</p>', duplicate + '停用.'],
  ['conditional template literal', html, '{{ a ? `停用` : "x" }}', duplicate + '停用.'],
  [
    'interpolated inline template',
    sample,
    '@Component({ template: `<p>${a}</p><b>停用</b>` }) class Sample {}',
    duplicate + '停用.',
  ],
  [
    'multiline inline template line number',
    sample,
    '@Component({ template: `<p>${\n  a\n}</p>\n<b>停用</b>` }) class Sample {}',
    duplicate + '停用.',
    4,
  ],
  ['inline template', sample, "const c = {template: '<p>停用</p>'};", duplicate + '停用.'],
  ['literal', sample, "const verb = '停用';", duplicate + '停用.'],
  ['tab title', routes, 'const title = `測試頁 | STDS`;', duplicate + '測試頁.'],
  [
    'duplicate definition',
    shared,
    "const words = { a: '停用', b: '停用' };",
    'Duplicate shared text: 停用',
  ],

  [
    'production static import',
    productionShots,
    `import { Host } from '../../e2e/ui-shots/host';\n${emptyRoutes}`,
    staticImportError,
  ],
  [
    'production routes with a component',
    productionShots,
    'export const shotRoutes = [{ component: Host }];',
    'Production shotRoutes must be declared as an empty array.',
  ],
  [
    'development static import',
    developmentShots,
    "import { Page } from './pages/sample-page';",
    staticImportError,
  ],
  [
    'production shot route',
    productionShots,
    hostImport,
    'Production shot routes must not load any modules.',
  ],
  [
    'development shot route',
    developmentShots,
    "import('./pages/sample-page')",
    'Development shot routes load only from ../../e2e/ui-shots/.',
  ],
  [
    'development shot route leaving the host directory',
    developmentShots,
    'import("../../e2e/ui-shots/../sample")',
    'Development shot routes load only from ../../e2e/ui-shots/.',
  ],
  ['page CSS', 'src/app/pages/sample.css', 'p {}', 'Pages and layout carry no CSS.'],
  ['CSS colour', css, 'p { color: #abc; }', 'No colour values in CSS.'],
  ['ng-deep', css, '::ng-deep p {}', 'No ::ng-deep.'],
  ['ant', css, '.ant-btn {}', 'No .ant-* selectors.'],
  ['important', css, 'p { display: flex !important; }', 'No !important.'],
  ['global CSS', 'src/styles.css', 'body {}', 'No global CSS in src/styles.css.'],
  [
    'colour',
    'src/app/sample.ts',
    "export const color = '#abc';",
    'Use a --stds-* variable from src/theme.less or an ng-zorro status name.',
  ],
  [
    'HTML colour',
    html,
    '<p style="color: #abc"></p>',
    'Use a --stds-* variable from src/theme.less or an ng-zorro status name.',
  ],
  ['nzColor', html, '<nz-tag nzColor="#invalid" />', 'No colour values in templates.'],
  ['page location', 'src/app/sample-page.ts', '', 'A *-page.ts belongs under src/app/pages/.'],
  [
    'route',
    routes,
    "import('./sample')",
    'Routes load only pages: point loadComponent at a *-page.ts under ./pages/, not ./sample.',
  ],
  [
    'missing HTML',
    'src/app/pages/missing-page.ts',
    '',
    "Keep the page's template in missing-page.html",
  ],
  ['frame', page + '.html', '<div></div>', 'Wrap the whole page in <app-page-frame>'],
  [
    'frame sibling',
    page + '.html',
    '<app-page-frame /><div></div>',
    'Wrap the whole page in <app-page-frame>',
  ],
  ['exclamation', html, '完成！', 'No exclamation marks in screen text.'],
  ['wording', html, '保存', 'Use Taiwanese wording: 儲存 instead of 保存.'],
  ['meter wording', html, '電錶', 'Use Taiwanese wording: 表 instead of 錶.'],
  ['form of address', html, '你', 'Use Taiwanese wording: 您 instead of 你.'],
  ['emoji', html, '😀', 'No emoji in screen text.'],
];

const dependencies = [
  ['primeng', 'No other UI component libraries.'],
  ['redux', 'No state management libraries.'],
  ['axios', 'No extra HTTP clients.'],
].map(([name, message]) => [
  name,
  'package.json',
  JSON.stringify({ dependencies: { [name]: '1' } }),
  `${name}: ${message}`,
]);

function check(script, files, samples) {
  function run(t, changes) {
    const cwd = mkdtempSync(join(tmpdir(), 'stds-'));
    t.after(() => rmSync(cwd, { recursive: true, force: true }));
    mkdirSync(join(cwd, 'scripts'));
    copyFileSync(join(import.meta.dirname, script), join(cwd, 'scripts', script));
    symlinkSync(
      join(import.meta.dirname, '../node_modules'),
      join(cwd, 'node_modules'),
      'junction',
    );
    for (const [file, text] of Object.entries({ ...files, ...changes })) {
      mkdirSync(dirname(join(cwd, file)), { recursive: true });
      writeFileSync(join(cwd, file), text);
    }
    const { status, stdout, stderr } = spawnSync(process.execPath, [join('scripts', script)], {
      cwd,
      encoding: 'utf8',
    });
    assert.equal(stderr, '');
    assert.equal(status, changes ? 1 : 0, stdout);
    return stdout;
  }
  test(`${script} clean`, (t) => assert.equal(run(t), ''));
  for (const [name, file, text, message, line = 1] of samples) {
    test(`${script} ${name}`, (t) => {
      const output = run(t, { [file]: text });
      assert.ok(output.startsWith(`${file}:${line}: ${message}`), output);
    });
  }
}

check(
  'check-ui-rules.mjs',
  {
    'src/styles.css': '',
    [shared]:
      "export const pageNames = { test: '測試頁' }; export const common = { deactivate: '停用' };",
    [html]: '<!-- <p>停用</p> --><p title="測試頁說明">確定要停用某人嗎？</p>',
    'src/app/dynamic.html': '<p>{{ `停用${name}` }}</p>',
    [sample]: [
      'const c = { template: `<p>停用${name}</p><b>${name}停用</b>` };',
      "// '停用'",
      "/* '測試頁' */",
      "const question = '確定要停用某人嗎？';",
      'const message = `停用${name}`;',
      "const title = '測試頁 | STDS 其他';",
    ].join('\n'),
    'src/app/example.spec.ts': "const expected = '停用';",
    'src/app/api/generated/example.ts': "const label = '測試頁';",
    [routes]: '',
    [productionShots]: emptyRoutes,
    [developmentShots]: hostImport,
    [page + '.ts']: '',
    [page + '.html']: '<app-page-frame />',
  },
  ui,
);
check('check-dependencies.mjs', { 'package.json': '{}' }, dependencies);
