import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, before, beforeEach, test } from 'node:test';

const script = join(import.meta.dirname, 'affected.mjs');
const page = (name, extra = '') =>
  `import '../templates/table';\n${extra}export class ${name} {}\n`;
const project = {
  'package.json': '{}',
  'src/main.ts': "import './app/app';\nimport './app/app.routes';\n",
  'src/app/app.ts': "import './core/text';\n",
  'src/app/core/text.ts': '',
  'src/app/core/money.ts': '',
  'src/app/core/money.spec.ts': "import './money';\n",
  'src/app/api/generated/model.ts': '',
  'src/app/templates/table.ts':
    "@Component({ templateUrl: './table.html' })\nexport class Table {}\n",
  'src/app/templates/table.html': '',
  'src/app/pages/rooms.ts': page(
    'Rooms',
    "import '../core/money';\nimport '../api/generated/model';\n",
  ),
  'src/app/pages/rooms.spec.ts': "import './rooms';\n",
  'src/app/pages/users.ts': page('Users', "import '../core/text';\n"),
  'src/app/pages/users.spec.ts': "import './users';\n",
  'src/app/pages/login.ts': '',
  'src/app/app.routes.ts': `
    const rooms = () => import('./pages/rooms').then((m) => m.Rooms);
    function userForm(path) {
      return [{ path, loadComponent: () => import('./pages/users').then((m) => m.Users) }];
    }
    export const routes = [
      { path: 'rooms/:id/edit', loadComponent: rooms },
      ...userForm('users/new'),
      { path: 'login', loadComponent: () => import('./pages/login').then((m) => m.Login) },
    ];`,
  'e2e/ui-shots/harness.ts': '',
  'e2e/ui-shots/data.ts': '',
  'e2e/ui-shots/rooms.shots.ts': "import './data';\npage.goto(`/rooms/${id}/edit?tab=1`);\n",
  'e2e/ui-shots/users.shots.ts':
    "import './data';\nconst path = '/users';\npage.goto(`${path}/new`);\n",
  'e2e/ui-shots/login.shots.ts': "api('/api/v1/rooms');\npage.goto('/login');\n",
};
let root;

const git = (...args) => execFileSync('git', args, { cwd: root, stdio: 'ignore' });
const write = (file, text) => {
  mkdirSync(dirname(join(root, file)), { recursive: true });
  writeFileSync(join(root, file), text);
};
/** What a run would select after changing `files`. */
function selected(kind, files, env = {}) {
  for (const file of files) write(file, `${project[file] ?? ''}\n// changed\n`);
  const out = execFileSync('node', [script, kind, '--list'], {
    cwd: root,
    encoding: 'utf8',
    env: { ...process.env, CI: '', FULL: '', ...env },
  });
  return out
    .trim()
    .split('\n')
    .map((file) => file.replace(/^.*\//, '').replace(/\.(shots|spec)\.ts$/, ''))
    .sort()
    .join(' ');
}

before(() => {
  root = mkdtempSync(join(tmpdir(), 'affected-'));
  for (const [file, text] of Object.entries(project)) write(file, text);
  git('init', '-q');
  git('add', '.');
  git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'commit', '-qm', 'base');
  git('update-ref', 'refs/remotes/origin/dev', 'HEAD');
});
after(() => rmSync(root, { recursive: true, force: true }));
beforeEach(() => {
  git('reset', '-q', '--hard', 'origin/dev');
  git('clean', '-qfd');
});

test('no change selects nothing', () => {
  assert.equal(selected('specs', []), '');
  assert.equal(selected('shots', []), '');
});

test('a page selects its own spec and the shots that open it', () => {
  assert.equal(selected('specs', ['src/app/pages/rooms.ts']), 'rooms');
  assert.equal(selected('shots', ['src/app/pages/rooms.ts']), 'rooms');
});

test('a route built by a function and a partly unknown address are followed', () => {
  assert.equal(selected('shots', ['src/app/pages/users.ts']), 'users');
});

test('a template file selects every page that uses it', () => {
  assert.equal(selected('specs', ['src/app/templates/table.html']), 'rooms users');
  assert.equal(selected('shots', ['src/app/templates/table.html']), 'rooms users');
});

test('shared code selects its importers', () => {
  assert.equal(selected('specs', ['src/app/core/money.ts']), 'money rooms');
  assert.equal(selected('shots', ['src/app/core/money.ts']), 'rooms');
});

test('committed changes count too', () => {
  write('src/app/pages/rooms.ts', '');
  git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'commit', '-qam', 'work');
  assert.equal(selected('shots', []), 'rooms');
});

test('a new or changed test file runs', () => {
  assert.equal(selected('specs', ['src/app/pages/new.spec.ts']), 'new');
  assert.equal(selected('shots', ['e2e/ui-shots/login.shots.ts']), 'login');
});

test('a shot file that names no known page always runs with a change', () => {
  assert.equal(selected('shots', ['e2e/ui-shots/other.shots.ts']), 'other');
  git('add', '.');
  assert.equal(selected('shots', ['src/app/pages/rooms.ts']), 'other rooms');
});

test('generated types, routes and code every screen loads are left to CI', () => {
  const files = ['src/app/api/generated/model.ts', 'src/app/app.routes.ts', 'e2e/ui-shots/data.ts'];
  assert.equal(selected('shots', [...files, 'src/app/core/text.ts']), '');
  assert.equal(selected('specs', ['src/app/core/text.ts']), 'users');
});

test('changes that reach everything, FULL and CI select all', () => {
  assert.equal(selected('specs', [], { FULL: '1' }), 'all');
  assert.equal(selected('shots', [], { CI: 'true' }), 'all');
  for (const file of ['src/app/app.ts', 'e2e/ui-shots/harness.ts']) {
    assert.equal(selected('shots', [file]), 'all');
    git('reset', '-q', '--hard');
  }
  assert.equal(selected('specs', ['package.json']), 'all');
});

test('without origin/dev everything runs', () => {
  git('update-ref', '-d', 'refs/remotes/origin/dev');
  try {
    assert.equal(selected('specs', []), 'all');
  } finally {
    git('update-ref', 'refs/remotes/origin/dev', 'HEAD');
  }
});
