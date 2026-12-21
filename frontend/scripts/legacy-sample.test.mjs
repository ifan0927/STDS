import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('../../scripts/legacy/sample-db.sh', import.meta.url));
const checks = readFileSync(
  new URL('../../scripts/legacy/deidentify-check.sql', import.meta.url),
  'utf8',
);
const versions = [...checks.matchAll(/^SELECT [^;\r\n]*, '(check-v([0-9]+))' AS version;$/gm)];
assert.equal(
  versions.length,
  1,
  "Expected exactly one 'check-vN' AS version in deidentify-check.sql",
);
const [, version, digits] = versions[0];
const next = `check-v${Number(digits) + 1}`;
const marker = `-- STDS de-identified sample, ${version} PASSED`;

function runImport(t, contents, checkVersion = version) {
  const dir = mkdtempSync(join(tmpdir(), 'legacy-sample-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  let entry = script;
  if (checkVersion !== version) {
    const legacy = join(dir, 'scripts', 'legacy');
    mkdirSync(legacy, { recursive: true });
    entry = join(legacy, 'sample-db.sh');
    copyFileSync(script, entry);
    writeFileSync(
      join(legacy, 'deidentify-check.sql'),
      checks.replace(versions[0][0], versions[0][0].replace(version, checkVersion)),
    );
  }
  const sample = join(dir, 'sample.sql');
  if (contents !== undefined) writeFileSync(sample, contents);

  // Stop at the first Docker call, even for a valid sample.
  const log = join(dir, 'docker-called');
  writeFileSync(join(dir, 'docker'), '#!/bin/sh\necho called >> "$DOCKER_LOG"\nexit 97\n', {
    mode: 0o700,
  });
  const result = spawnSync(entry, ['import', sample], {
    cwd: dir,
    env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, DOCKER_LOG: log },
    encoding: 'utf8',
    timeout: 5000,
  });
  assert.ifError(result.error);
  assert.equal(result.signal, null);
  return { called: existsSync(log), status: result.status, output: result.stdout + result.stderr };
}

const invalid = /invalid|incorrect|mismatch|does not match|missing marker|無效|不符|缺少/i;
const rejected = [
  ['missing file', undefined, /not found|no such file|does not exist|找不到|不存在/i],
  ['empty file', '', /empty|空檔|空白|為空/i],
  ['different first line', 'PRIVATE_SENTINEL\n', invalid],
  ['marker only on line two', `PRIVATE_SENTINEL\n${marker}\n`, invalid],
  ['failed check', marker.replace('PASSED', 'FAILED') + '\n', invalid],
  ['leading text', `PRIVATE_SENTINEL ${marker}\n`, invalid],
  ['trailing text', `${marker} PRIVATE_SENTINEL\n`, invalid],
  ['older version', marker.replace(version, `check-v${Number(digits) - 1}`) + '\n', invalid],
  ['newer version', marker.replace(version, next) + '\n', invalid],
  ['missing version', marker.replace(version, 'check-v') + '\n', invalid],
  ['non-numeric version', marker.replace(version, 'check-vX') + '\n', invalid],
];

for (const [name, contents, reason] of rejected) {
  test(`legacy sample rejects ${name} before Docker`, (t) => {
    const { called, status, output } = runImport(t, contents);
    assert.equal(called, false);
    assert.notEqual(status, 0);
    assert.match(output, reason);
    assert.match(output, /first line|第一行|首行/i);
    assert.ok(output.includes(marker));
    if (contents) assert.ok(!output.includes(contents.split('\n')[0]));
  });
}

for (const [name, contents] of [
  ['LF', marker + '\n'],
  ['CRLF', marker + '\r\n'],
]) {
  test(`legacy sample accepts ${version} with ${name}`, (t) => {
    const { called, output } = runImport(t, contents);
    assert.ok(called, output);
  });
}

test('legacy sample follows a version change in deidentify-check.sql', (t) => {
  const updated = marker.replace(version, next);
  const { called, output } = runImport(t, updated + '\n', next);
  assert.ok(called, output);
});
