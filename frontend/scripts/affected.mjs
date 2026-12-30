// Runs the frontend tests or the ui-shots that a change can affect, so that a
// local run does not grow with the project. CI runs all of them.
//
//   node scripts/affected.mjs specs|shots [--list] [arguments for the runner]
//
// A change is everything since the merge base with origin/dev, committed or
// not. A spec is affected when it imports a changed file, directly or not. A
// shot file is affected when it, or a page whose address it names, does.
// FULL=1, CI, or a change this script cannot follow runs everything.
import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, globSync, readFileSync, statSync } from 'node:fs';
import { posix } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

// Reach every screen without an import: dependencies, build and test settings,
// global styles, and the frame around every page.
const FULL = [
  /^(angular|package|package-lock|tsconfig[\w.]*)\.json$/,
  /^scripts\/affected\.mjs$/,
  /^src\/(index\.html|main\.ts|test[\w-]*\.ts|styles\.\w+|.*\.less)$/,
  /^public\//,
];
const FULL_SHOTS = [
  /^playwright\.ui-shots\.config\.ts$/,
  /^e2e\/ui-shots\/harness\.ts$/,
  /^src\/app\/app\.(ts|html|css)$/,
  /^src\/app\/templates\/shell\//,
];
// Only types and request functions; type checking covers a changed contract.
const GENERATED = /^src\/app\/api\/generated\//;
// Reached by every screen but seldom changing one. Left to the full run in CI.
const CI_ONLY_SHOTS = [
  /^src\/app\/(.*\/)?[\w.-]*routes(\.development)?\.ts$/,
  /^src\/app\/app\.(config|menu)\.ts$/,
];

const matches = (file, rules) => rules.some((rule) => rule.test(file));
const parse = (file) =>
  ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);

function resolve(from, name) {
  if (!name.startsWith('.')) return [];
  const path = posix.normalize(posix.join(posix.dirname(from), name));
  return [path, `${path}.ts`, `${path}/index.ts`]
    .filter((file) => existsSync(file) && statSync(file).isFile())
    .slice(0, 1);
}

const direct = new Map();
/** The files `file` needs: imports, component templates and styles. */
function needs(file) {
  if (!direct.has(file)) {
    const names = [];
    const visit = (node) => {
      if (
        (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) &&
        node.moduleSpecifier !== undefined
      ) {
        names.push(node.moduleSpecifier.text);
      } else if (
        ts.isPropertyAssignment(node) &&
        ['templateUrl', 'styleUrl', 'styleUrls'].includes(node.name.getText())
      ) {
        const values = ts.isArrayLiteralExpression(node.initializer)
          ? node.initializer.elements
          : [node.initializer];
        names.push(...values.filter(ts.isStringLiteralLike).map((value) => value.text));
      } else if (isLazyImport(node)) {
        // Routes name every page; a page is followed from its address instead.
        if (!/routes(\.development)?\.ts$/.test(file)) names.push(node.arguments[0].text);
      }
      ts.forEachChild(node, visit);
    };
    if (file.endsWith('.ts')) visit(parse(file));
    direct.set(
      file,
      names.flatMap((name) => resolve(file, name)),
    );
  }
  return direct.get(file);
}

function isLazyImport(node) {
  return (
    ts.isCallExpression(node) &&
    node.expression.kind === ts.SyntaxKind.ImportKeyword &&
    ts.isStringLiteralLike(node.arguments[0])
  );
}

function reach(files) {
  const seen = new Set(files);
  for (const file of seen) for (const next of needs(file)) seen.add(next);
  return seen;
}

function closest(node, test) {
  let found = node.parent;
  while (found && !test(found)) found = found.parent;
  return found;
}

/** Every lazy page with its addresses; null when they cannot be read. */
function pages(files) {
  const found = [];
  for (const file of files) {
    const source = parse(file);
    const all = [];
    const collect = (node) => {
      all.push(node);
      ts.forEachChild(node, collect);
    };
    collect(source);
    const property = (object, name) => object.properties.find((p) => p.name?.getText() === name);
    const addresses = (route) => {
      const path = property(route, 'path');
      if (path && ts.isPropertyAssignment(path) && ts.isStringLiteralLike(path.initializer)) {
        return [path.initializer.text];
      }
      // `path` is the first parameter of a function that builds the routes.
      const name = closest(route, ts.isFunctionDeclaration)?.name?.text;
      const calls = all.filter((n) => ts.isCallExpression(n) && n.expression.getText() === name);
      const texts = calls.map((call) => call.arguments[0]);
      return texts.length > 0 && texts.every(ts.isStringLiteralLike)
        ? texts.map((text) => text.text)
        : [];
    };
    const isRoute = (node) =>
      ts.isObjectLiteralExpression(node) && property(node, 'path') !== undefined;
    for (const node of all.filter(isLazyImport)) {
      const inline = closest(node, isRoute);
      const name = closest(node, ts.isVariableDeclaration)?.name.getText();
      const routes = inline
        ? [inline]
        : all.filter(
            (n) => isRoute(n) && property(n, 'loadComponent')?.initializer?.getText() === name,
          );
      const paths = [...new Set(routes.flatMap(addresses))];
      for (const page of resolve(file, node.arguments[0].text)) {
        found.push({ page, paths: paths.length > 0 ? paths : null });
      }
    }
  }
  return found;
}

/** Addresses a shot file names, with `*` for a part known only at run time. */
function addresses(file) {
  const found = new Set();
  const add = (text) => {
    const address = text.split(/[?#]/)[0];
    if (/^(\/|\*\/)/.test(address) && !/^\*?\/(api|auth)\//.test(address)) found.add(address);
  };
  const visit = (node) => {
    if (ts.isStringLiteralLike(node)) {
      const joined = ts.isBinaryExpression(node.parent) && node.parent.left === node;
      add(joined && node.text.endsWith('/') ? `${node.text}*` : node.text);
    } else if (ts.isTemplateExpression(node)) {
      add(node.head.text + node.templateSpans.map((span) => `*${span.literal.text}`).join(''));
    }
    ts.forEachChild(node, visit);
  };
  visit(parse(file));
  return [...found];
}

function leadsTo(address, path) {
  const want = path.split('/');
  let have = address.replace(/^\//, '').split('/');
  // A leading unknown part can hold several segments: compare the end only.
  if (address.startsWith('*')) {
    have = have.slice(1);
    want.splice(0, want.length - have.length);
  }
  return (
    have.length === want.length &&
    have.every((part, i) => want[i].startsWith(':') || part.includes('*') || part === want[i])
  );
}

/** The affected files of a kind, or null for all of them. */
function affected(kind, changed) {
  if (changed.some((file) => matches(file, kind === 'shots' ? [...FULL, ...FULL_SHOTS] : FULL)))
    return null;
  if (kind === 'specs') {
    const own = new Set(changed.filter((file) => !GENERATED.test(file)));
    return globSync('src/**/*.spec.ts').filter((spec) =>
      [...reach([spec])].some((f) => own.has(f)),
    );
  }
  const routes = globSync('src/app/**/*routes{,.development}.ts');
  const everywhere = reach(['src/main.ts']);
  const own = new Set(
    changed.filter(
      (file) =>
        !GENERATED.test(file) &&
        !matches(file, CI_ONLY_SHOTS) &&
        !(file.startsWith('src/app/core/') && everywhere.has(file)),
    ),
  );
  if (own.size === 0) return [];
  const hit = (files) => [...reach(files)].some((file) => own.has(file));
  const screens = pages(routes).map((screen) => ({ ...screen, hit: hit([screen.page]) }));
  return globSync('e2e/ui-shots/**/*.shots.ts').filter((shot) => {
    // Data shared by the shots is left to CI; the shot file that needed it changed too.
    if (own.has(shot)) return true;
    const named = addresses(shot);
    const opened = screens.filter(
      ({ paths }) => paths === null || paths.some((p) => named.some((a) => leadsTo(a, p))),
    );
    return opened.length === 0 || opened.some((screen) => screen.hit);
  });
}

function git(...args) {
  return execFileSync('git', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
}

/** Files of this project changed since origin/dev, or null when unknown. */
function changes() {
  try {
    const base = git('merge-base', 'origin/dev', 'HEAD').trim();
    return [
      git('diff', '--name-only', '--no-renames', '--relative', '-z', base),
      git('ls-files', '--others', '--exclude-standard', '-z'),
    ].flatMap((out) => out.split('\0').filter(Boolean));
  } catch {
    return null;
  }
}

function main([kind, ...rest]) {
  const list = rest[0] === '--list';
  const args = list ? rest.slice(1) : rest;
  const off = (value) => ['', '0', 'false'].includes(value ?? '');
  // Arguments mean the caller chose what to run.
  const whole = args.length > 0 || !off(process.env.FULL) || !off(process.env.CI);
  const changed = whole ? null : changes();
  const files = changed && affected(kind, changed);
  if (list) {
    console.log(files ? files.join('\n') : 'all');
    return 0;
  }
  if (files) {
    console.log(`affected ${kind}: ${files.length} files (FULL=1 runs all; CI always does)`);
    for (const file of files) console.log(`  ${file}`);
    if (files.length === 0) return 0;
  }
  const [command, base, only] =
    kind === 'shots'
      ? ['playwright', ['test', '-c', 'playwright.ui-shots.config.ts'], files ?? []]
      : ['ng', ['test', '--watch=false'], (files ?? []).map((file) => `--include=${file}`)];
  return spawnSync('npx', [command, ...base, ...only, ...args], { stdio: 'inherit' }).status ?? 1;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  if (!['specs', 'shots'].includes(process.argv[2])) {
    console.error('usage: affected.mjs specs|shots [--list] [arguments for the runner]');
    process.exit(2);
  }
  process.exit(main(process.argv.slice(2)));
}
