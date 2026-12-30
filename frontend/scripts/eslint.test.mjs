import assert from 'node:assert/strict';
import test from 'node:test';
import { ESLint } from 'eslint';

const eslint = new ESLint();
const app = 'src/app/sample.ts';
const page = 'src/app/pages/sample.ts';
const html = 'src/app/pages/sample.html';
const spec = 'src/app/sample.spec.ts';
const syntax = 'no-restricted-syntax';
const layout = 'stds/page-layout';

function sample(filePath, name, source, ruleId, message) {
  test(`${filePath} ${name}`, async () => {
    const [result] = await eslint.lintText(source, { filePath });
    const messages = result.messages.filter((m) => m.ruleId === ruleId).map((m) => m.message);
    assert.ok(
      messages.some((m) => m.includes(message)),
      JSON.stringify({ ruleId, message, actual: result.messages }),
    );
  });
}

sample(app, 'any', 'export type X = any;', '@typescript-eslint/no-explicit-any', 'Unexpected any.');
sample(
  app,
  'max-lines',
  '//\n'.repeat(251),
  'max-lines',
  'File has too many lines (251). Maximum allowed is 250.',
);

const prefix = 'The selector should start with one of these prefixes: "app"';
for (const [kind, selector] of [
  ['Component', 'bad-name'],
  ['Directive', '[badName]'],
]) {
  sample(
    app,
    kind,
    `@${kind}({selector: '${selector}'}) export class Sample {}`,
    `@angular-eslint/${kind.toLowerCase()}-selector`,
    prefix,
  );
}

const format = 'Show dates, times and amounts with formatDateTime/formatDate/formatMoney';
const backend = 'Call the backend through the generated client';
function importSample(file, name, module, message) {
  sample(
    file,
    name,
    `import { ${name} } from '${module}'; export { ${name} };`,
    'no-restricted-imports',
    `'${name}' import from '${module}' is restricted. ${message}`,
  );
}
for (const file of [app, spec]) {
  importSample(file, 'DatePipe', '@angular/common', format);
  importSample(file, 'CommonModule', '@angular/common', 'Import only the directives you use');
}
importSample(app, 'HttpClient', '@angular/common/http', backend);
for (const [name, source] of [
  ['fetch', "fetch('/')"],
  ['XMLHttpRequest', 'new XMLHttpRequest()'],
]) {
  sample(app, name, source, 'no-restricted-globals', `Unexpected use of '${name}'. ${backend}`);
}
for (const name of ['window.fetch', 'globalThis.fetch']) {
  sample(
    app,
    name,
    `${name}('/')`,
    'no-restricted-properties',
    `'${name}' is restricted from being used. ${backend}`,
  );
}
for (const file of [app, page, 'src/app/templates/sample.ts', 'src/app/core/sample.ts']) {
  sample(file, 'toLocaleString', 'new Date().toLocaleString()', syntax, format);
  sample(file, 'Intl', 'new Intl.NumberFormat()', syntax, format);
}
for (const [name, source, message] of [
  [
    'styles',
    "@Component({styles: ['p {}']}) export class Sample {}",
    'Pages and layout carry no CSS.',
  ],
  ['NzModalService', 'inject(NzModalService)', 'Use ConfirmDialog for confirmations'],
  [
    'NzNotificationService',
    'inject(NzNotificationService)',
    'Use NzMessageService for action feedback',
  ],
])
  sample(page, name, source, syntax, message);

const screenText = 'Move screen text to a named constant or a named function';
for (const filePath of [
  'src/app/templates/sample.ts',
  'src/app/core/sample.ts',
  'src/app/core/format.ts',
]) {
  sample(filePath, 'class text', "export class Sample { label = '載入中'; }", syntax, screenText);
  sample(
    filePath,
    'class template',
    'export class Sample { label = `停用${name}`; }',
    syntax,
    screenText,
  );
  test(`${filePath} named text outside class`, async () => {
    const [result] = await eslint.lintText(
      "const question = '確定要停用某人嗎？'; export class Sample { label = question; }",
      { filePath },
    );
    assert.deepEqual(result.messages, []);
  });
}
const pageSpec = 'src/app/pages/sample.spec.ts';
for (const [name, member] of [
  ['method', "save() { return '已儲存'; }"],
  ['field', "label = '全部';"],
  ['template literal', 'title(name: string) { return `${name} 的角色`; }'],
  ['separator', "join() { return [].join('、'); }"],
  ['constructor', "constructor() { show('已儲存'); }"],
  ['getter', "get title() { return '人員管理'; }"],
  ['callback', "save() { later(() => show('已儲存')); }"],
]) {
  sample(page, name, `export class Sample { ${member} }`, syntax, screenText);
}
sample(
  'src/app/layout/sample.ts',
  'layout',
  "export class Sample { mark = '：'; }",
  syntax,
  screenText,
);
sample(pageSpec, 'feedback in specs', 'inject(NzModalService)', syntax, 'Use ConfirmDialog');

for (const [filePath, name, source] of [
  ['src/app/core/format.ts', 'formatting', 'new Date().toLocaleString();'],
  [page, 'constant', "export const label = '全部';"],
  [page, 'function', 'export function title(name: string) { return `指派角色：${name}`; }'],
  [page, 'comment', "export class Sample { /* '全部' */ label = ''; }"],
  [page, 'inline template', "@Component({template: '<p>人員管理</p>'}) export class Sample {}"],
  [pageSpec, 'test data', "export class Sample { label = '全部'; }"],
]) {
  test(`${filePath} ${name}`, async () => {
    const [result] = await eslint.lintText(source, { filePath });
    assert.deepEqual(result.messages, []);
  });
}

for (const [tag, attr] of [
  ['a', 'nzType="link"'],
  ['button', 'nzType="text"'],
  ['button', 'nzType="primary"'],
  ['button', `[nzType]="c ? 'link' : null"`],
  ['button', '[nzType]="`link`"'],
  ['button', `[nzType]="'link'"`],
  ['a', `[nzType]="'text'"`],
]) {
  sample(
    html,
    `row action ${tag} ${attr}`,
    `<app-row-actions>@if (allowed) { <${tag} nz-button ${attr}>Edit</${tag}> }</app-row-actions>`,
    'stdsButtons/row-actions',
    'Use default buttons inside app-row-actions.',
  );
}

sample(
  html,
  'row action inside a wrapper',
  '<app-row-actions><div><button nz-button nzType="link">Edit</button></div></app-row-actions>',
  'stdsButtons/row-actions',
  'Use default buttons inside app-row-actions.',
);

test('row action icons and elements without nz-button may use nzType', async () => {
  const [result] = await eslint.lintText(
    `<app-row-actions>
      <button nz-button nzSize="small"><nz-icon nzType="link" /></button>
      <button nzType="text">Edit</button>
    </app-row-actions>`,
    { filePath: html },
  );
  assert.deepEqual(result.messages, []);
});

test('default row buttons and unrelated link and text controls', async () => {
  const [result] = await eslint.lintText(
    `<app-row-actions>
      <a nz-button nzSize="small" href="/edit">Edit</a>
      <button nz-button nzDanger nzSize="small">Delete</button>
      <nz-icon nzType="link" />
    </app-row-actions>
    <button nz-button nzType="text">Logout</button>
    <a nz-button nzType="link" href="/add">Add</a>`,
    { filePath: html },
  );
  assert.deepEqual(result.messages, []);
});

for (const [name, replacement] of [
  ['nz-table', 'app-list or app-panel-table'],
  ['nz-card', 'app-panel'],
  ['nz-layout', 'app-shell'],
  ['nz-header', 'app-shell or app-page-frame'],
  ['nz-popconfirm', 'ConfirmDialog'],
]) {
  const source =
    name === 'nz-popconfirm' ? '<button nz-popconfirm></button>' : `<${name}></${name}>`;
  sample(html, name, source, layout, `Use ${replacement} instead of ${name}.`);
}
for (const name of ['nz-row', 'nz-col']) {
  sample(
    html,
    name,
    `<div ${name}></div>`,
    layout,
    `Use app-grid for blocks. ${name} is only allowed inside a form.`,
  );
}
sample(
  html,
  'nz-flex',
  '<div nz-flex><app-panel /></div>',
  layout,
  'Use app-grid instead of nz-flex to arrange blocks.',
);
for (const attr of ['style="display:flex"', '[ngStyle]="styles"', '[style.width]="width"']) {
  sample(html, attr, `<div ${attr}></div>`, syntax, 'No inline styles in pages or layout.');
}
sample(
  html,
  'accessibility',
  '<img src="photo">',
  '@angular-eslint/template/alt-text',
  '<img/> element must have a text alternative.',
);

for (const form of ['form', 'app-form-page']) {
  for (const block of ['app-panel', 'app-list', 'app-grid', 'app-form-page']) {
    sample(
      html,
      `${block} inside ${form}`,
      `<${form}>@if (ready) { <div nz-row><div nz-col><${block} /></div></div> }</${form}>`,
      layout,
      `Keep ${block} outside forms.`,
    );
  }
  test(`field columns inside ${form}`, async () => {
    const [result] = await eslint.lintText(
      `<${form}><div nz-row><div nz-col><input /></div></div></${form}><app-panel />`,
      { filePath: html },
    );
    assert.deepEqual(result.messages, []);
  });
}

sample(
  html,
  'form page nested under a panel',
  '<app-panel><div><app-form-page /></div></app-panel>',
  layout,
  'Remove the outer app-panel.',
);

for (const directive of ['nz-form', '[formGroup]="form"']) {
  sample(
    'src/app/layout/sample.html',
    `panel under ${directive}`,
    `<div ${directive}>@if (ready) { <div><app-panel /></div> }</div>`,
    layout,
    'Keep app-panel outside forms.',
  );
  test(`fields under ${directive} in a panel`, async () => {
    const [result] = await eslint.lintText(
      `<app-panel><div ${directive}><input /></div></app-panel>`,
      { filePath: html },
    );
    assert.deepEqual(result.messages, []);
  });
}

for (const source of [
  "import { Validators as V } from '@angular/forms'; export const check = V.required;",
  'control.addValidators(check);',
  'const v = c => null; new FormControl("", v);',
  'new FormGroup({}, check);',
  'new FormArray([], [check]);',
  'new FormControl("", {}, asyncCheck);',
  'new FormGroup({}, { validators: check });',
  'new FormArray([], { "asyncValidators": asyncCheck });',
  'fb.control("", check);',
  'fb.group({}, check);',
  'fb.array([], check);',
  'fb.control("", {}, asyncCheck);',
  'fb.group({ email: ["", check] });',
  'fb.group({ email: ["", , asyncCheck] });',
  'new FormRecord({}, check);',
  'new UntypedFormControl("", check);',
  'new UntypedFormGroup({}, check);',
  'new UntypedFormArray([], check);',
  'fb.record({}, check);',
  'fb.record({ a: ["", check] });',
  'fb.array([["", check]]);',
  'fb.group({}, { validator: check });',
  'fb.group({}, { asyncValidator: check });',
  'const config = { email: ["", check] }; fb.group(config);',
  'fb.record(config);',
  "import { FormControl as FC } from '@angular/forms'; new FC('', check);",
  "import * as forms from '@angular/forms'; new forms.FormControl('', check);",
  'new FormControl(...args);',
  'fb.control(...args);',
  "import { required as check } from '@angular/forms/signals'; check(path);",
  "import * as signals from '@angular/forms/signals'; signals.validateTree(path, check);",
  'export type Errors = ValidationErrors;',
  'new FormControl("", c => c.value ? null : { missing: true });',
  'export const result = control.value!.length > 5;',
  'export const result = control.value!.trim() === "";',
  'export const result = (control.value as string).length > 5;',
  'export const result = (control.value satisfies string).length > 5;',
  'export const result = (control.value ?? "").length === 0;',
  'export const result = (control.value ?? "").trim() === "";',
  'export const result = (control.value ?? "") === "";',
  'export const result = !(control.value ?? "").length;',
  'export const result = (fallback || control.value) === "";',
  'export const result = !(control.value as string);',
  'export const result = control.value.length > 100;',
  'export const result = control.value?.length > 5;',
  'export const result = control.value.trim().length === 0;',
  'export const result = control.value.trim() === "";',
  'export const result = form.getRawValue().name === "";',
  'export const result = form.value.name.length > 20;',
  'export const result = !control.value.length;',
  'export const result = "" === control.value;',
  'export const result = !form.getRawValue().name;',
  'export const invalid = value.length > 100;',
  'export const missing = control.value === "";',
  'export const missing = !control.value;',
  'export const invalid = /abc/.test(value);',
  "import { z } from 'zod'; export const name = z.string();",
]) {
  sample(page, source, source, syntax, 'Use contractChecks');
}
for (const attribute of [
  'max="5"',
  '[max]="limit"',
  'required',
  '[pattern]="rule"',
  'maxlength="100"',
  'maxLength="100"',
  '[maxLength]="100"',
]) {
  sample(html, attribute, `<input ${attribute} />`, layout, 'Use contractChecks');
}

for (const attribute of ['required', '[min]="1"', 'maxlength="5"', '[attr.max]="limit"']) {
  sample(
    html,
    `repeatable rows with ${attribute}`,
    `<app-repeatable-rows [max]="5" ${attribute} />`,
    layout,
    'Use contractChecks',
  );
}

for (const source of [
  "import { generatedSchemas as token } from './core/contract-checks'; export { token };",
  "export * from './core/contract-checks';",
  'inject(checks.generatedSchemas);',
  'inject(checks[`generatedSchemas`]);',
  "import * as c from '../core/contract-checks'; Object.values(c);",
  "import('../core/contract-checks');",
  'import(`../core/contract-checks`);',
  "inject(checks['generatedSchemas']);",
]) {
  sample(app, source, source, 'stdsContract/test-schemas-only', 'Only specs');
}

for (const [filePath, source] of [
  [
    page,
    "import { contractChecks } from '../core/contract-checks'; contractChecks(schema, controls, labels, focus);",
  ],
  [page, "import { form } from '@angular/forms/signals'; form(model);"],
  [
    page,
    "import { FormControl } from '@angular/forms'; new FormControl('', { nonNullable: true });",
  ],
  [page, 'fb.record({ email: [""] }); fb.array([[""]]);'],
  [page, 'export const result = !this.result.value();'],
  [page, 'export const result = (this.result.value()?.items ?? []).length > 0;'],
  [page, 'export const result = (query.q ?? "") === "";'],
  [page, 'export const result = this.result.value().items.length > 0;'],
  [page, 'export const result = items.length > 0;'],
  [page, 'export const result = !items.length;'],
  [page, 'export const result = phones.length < 5;'],
  [page, 'export const result = query.q === "";'],
  [page, 'export const result = this.result.value().name === "";'],
  [page, 'export const result = !this.result.value().items.length;'],
  [page, 'new FormControl([], { nonNullable: true });'],
  [page, 'fb.group({ email: [""] }, { updateOn: "blur" });'],
  [html, '<app-repeatable-rows [max]="5" />'],
  [html, '<app-repeatable-rows max="5" />'],
  [html, '<input [attr.maxLength]="emailMax" />'],
  [html, '<input [attr.maxlength]="emailMax" />'],
  [spec, "import { generatedSchemas } from './core/contract-checks'; inject(generatedSchemas);"],
  ['src/app/core/contract-checks.ts', 'export const generatedSchemas = token;'],
]) {
  test(`${filePath} allows ${source}`, async () => {
    const [result] = await eslint.lintText(source, { filePath });
    assert.deepEqual(result.messages, []);
  });
}

for (const attr of ['nzWidth="120px"', '[nzWidth]="width"']) {
  sample(html, attr, `<th ${attr}>Code</th>`, layout, 'Use appColumn on th instead of nzWidth.');
}

for (const tag of ['th', 'col', 'td']) {
  const cell = (attr) => (tag === 'col' ? `<col ${attr}>` : `<${tag} ${attr}>Code</${tag}>`);
  for (const attr of ['width="400"', '[width]="size"', '[attr.width]="size"']) {
    sample(html, `${tag} ${attr}`, cell(attr), layout, 'Use appColumn on th instead of width.');
  }
  for (const attr of ['[style.width]="size"', '[style.width.px]="size"', 'style="width: 400px"']) {
    sample(html, `${tag} ${attr}`, cell(attr), syntax, 'No inline styles in pages or layout.');
  }
}

test('page headers accept column types and dialogs keep nzWidth', async () => {
  const [result] = await eslint.lintText(
    '<tr appListColumns><th appColumn="code">Code</th></tr><nz-modal nzWidth="520px" />',
    { filePath: html },
  );
  assert.deepEqual(result.messages, []);
});

const advice = 'Pick a column type first. Override only when no type fits.';
for (const reason of [
  '',
  'appColumnReason=""',
  'appColumnReason="   "',
  '[appColumnReason]="reason"',
  'appColumnReason="{{ reason }}"',
]) {
  sample(
    html,
    `invalid override reason: ${reason}`,
    `<th appColumn="code" [appColumnWidth]="200" ${reason}>Code</th>`,
    layout,
    `appColumnWidth requires a non-blank static appColumnReason. ${advice}`,
  );
}

for (const column of ['appColumn', 'appColumn=""', 'appColumn="   "', `[appColumn]="''"`]) {
  sample(
    html,
    `missing width: ${column}`,
    `<th ${column}>Code</th>`,
    layout,
    `An empty appColumn requires appColumnWidth. ${advice}`,
  );
}

for (const column of ['appColumn="code"', 'appColumn']) {
  test(`allows a documented width override with ${column}`, async () => {
    const [result] = await eslint.lintText(
      `<th ${column} [appColumnWidth]="200" appColumnReason="Includes site prefix">Code</th>`,
      { filePath: html },
    );
    assert.deepEqual(result.messages, []);
  });
}

for (const warning of [
  '@let locked = busy() || submission.outcomeUnknown(); @if (locked) { <nz-alert nzType="warning" /> }',
  '@if (submission.outcomeUnknown()) { <nz-alert nzType="warning" /> }',
  '<nz-alert [nzType]="\'warning\'" nzMessage="無法確認是否已儲存" />',
]) {
  sample(html, warning, warning, layout, 'Use app-panel-form');
}
