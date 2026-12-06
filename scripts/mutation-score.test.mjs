// @ts-check
// The gremlins mutation gate as a specification: each test is one report and the verdict the gate must reach.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { mutationScore, statusesOf } from './mutation-score.mjs';

const SCRIPT = fileURLToPath(new URL('./mutation-score.mjs', import.meta.url));

/**
 * A gremlins JSON report with the given statuses, one file per argument.
 * @param {...string[]} files
 */
const report = (...files) => ({
  go_module: 'github.com/agentic-work/solar',
  test_efficacy: 100,
  files: files.map((statuses, i) => ({
    file_name: `f${i}.go`,
    mutations: statuses.map((status, line) => ({ type: 'ARITHMETIC_BASE', status, line: line + 1, column: 1 })),
  })),
});

/** @param {number} n @param {string} status */
const times = (n, status) => Array.from({ length: n }, () => status);

test('timeouts count as detected, not-covered and skipped as undetected, and unviable mutants are left out', () => {
  const statuses = statusesOf(
    report(['KILLED', 'KILLED', 'TIMED OUT', 'LIVED'], ['NOT COVERED', 'SKIPPED', 'NOT VIABLE', 'NOT VIABLE']),
    'g.json',
  );

  assert.deepEqual(mutationScore(statuses), { detected: 3, viable: 6, percent: 50 });
});

test('a run with no viable mutant has no score', () => {
  assert.throws(() => mutationScore(statusesOf(report(['NOT VIABLE']), 'g.json')), /no viable mutants/);
});

test('a report that is not a gremlins report, or has a status the gate does not know, is rejected with its source', () => {
  const malformed = [
    { name: 'not an object', parsed: null, error: /^Error: not a gremlins report \(no files list\): g\.json$/ },
    { name: 'summary only', parsed: { test_efficacy: 90 }, error: /^Error: not a gremlins report/ },
    { name: 'file without mutations', parsed: { files: [{ file_name: 'a.go' }] }, error: /malformed file entry: g\.json/ },
    { name: 'unknown status', parsed: report(['KILLED', 'SURVIVED']), error: /unknown mutant status "SURVIVED" in f0\.go/ },
    { name: 'status missing', parsed: { files: [{ file_name: 'a.go', mutations: [{}] }] }, error: /unknown mutant status/ },
  ];
  for (const { name, parsed, error } of malformed) {
    assert.throws(() => statusesOf(parsed, 'g.json'), error, name);
  }
});

/** @param {object[]} reports @param {string} breakAt */
function runCli(reports, breakAt) {
  const dir = mkdtempSync(join(tmpdir(), 'mutation-score-'));
  try {
    const files = reports.map((r, i) => {
      const file = join(dir, `gremlins-${i}.json`);
      writeFileSync(file, JSON.stringify(r));
      return file;
    });
    return spawnSync(process.execPath, [SCRIPT, '--break', breakAt, ...files], { encoding: 'utf8' });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('the command passes at the break threshold and reports the score', () => {
  const { status, stdout } = runCli([report([...times(16, 'KILLED'), 'TIMED OUT', ...times(3, 'LIVED')])], '85');

  assert.equal(status, 0);
  assert.match(stdout, /^mutation score 85\.00% \(17 of 20 viable mutants detected\), break at 85%\n$/);
});

test('the command scores several reports together', () => {
  const { status, stdout } = runCli([report(times(9, 'KILLED')), report(['NOT COVERED'])], '90');

  assert.equal(status, 0);
  assert.match(stdout, /mutation score 90\.00% \(9 of 10 viable mutants detected\)/);
});

test('the command fails below the break threshold, counting not-covered mutants against the score', () => {
  const { status, stderr } = runCli([report([...times(11, 'KILLED'), 'NOT COVERED']), report(['LIVED'])], '85');

  assert.equal(status, 1);
  assert.match(stderr, /mutation score 84\.62% is below the break threshold of 85%/);
});

test('the command fails on a report it cannot read instead of passing with no score', () => {
  const { status, stdout, stderr } = runCli([{ test_efficacy: 100 }], '85');

  assert.equal(status, 3);
  assert.equal(stdout, '');
  assert.match(stderr, /mutation score unavailable: not a gremlins report \(no files list\): .*gremlins-0\.json/);
});

test('the command rejects a missing or non-numeric threshold, or no report, as a usage error', () => {
  for (const breakAt of ['', 'high', '101', '-5']) {
    assert.equal(runCli([report(['KILLED'])], breakAt).status, 2, `--break ${JSON.stringify(breakAt)}`);
  }
  assert.equal(spawnSync(process.execPath, [SCRIPT, '--break', '85'], { encoding: 'utf8' }).status, 2, 'no report');
});
