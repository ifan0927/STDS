import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('../../scripts/legacy/sample-db.sh', import.meta.url));
const marker = '-- STDS de-identified sample, check-v3 PASSED';

function runImport(t, contents) {
  const dir = mkdtempSync(join(tmpdir(), 'legacy-sample-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const sample = join(dir, 'sample.sql');
  if (contents !== undefined) writeFileSync(sample, contents);

  // Stop at the first Docker call, even for a valid sample.
  const log = join(dir, 'docker-called');
  writeFileSync(join(dir, 'docker'), '#!/bin/sh\necho called >> "$DOCKER_LOG"\nexit 97\n', {
    mode: 0o700,
  });
  const result = spawnSync(script, ['import', sample], {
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
  ['missing version', marker.replace('v3', 'v') + '\n', invalid],
  ['non-numeric version', marker.replace('v3', 'vX') + '\n', invalid],
];

for (const [name, contents, reason] of rejected) {
  test(`legacy sample rejects ${name} before Docker`, (t) => {
    const { called, status, output } = runImport(t, contents);
    assert.equal(called, false);
    assert.notEqual(status, 0);
    assert.match(output, reason);
    assert.match(output, /first line|第一行|首行/i);
    assert.ok(output.includes('-- STDS de-identified sample, check-vN PASSED'));
    if (contents) assert.ok(!output.includes(contents.split('\n')[0]));
  });
}

for (const [name, contents] of [
  ['LF', marker + '\n'],
  ['CRLF', marker.replace('v3', 'v12') + '\r\n'],
]) {
  test(`legacy sample accepts ${name}`, (t) => {
    const { called, output } = runImport(t, contents);
    assert.ok(called, output);
  });
}
