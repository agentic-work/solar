// @ts-check
// Mutation gate for gremlins. gremlins' own "efficacy" leaves out the mutants no test reaches, so this script scores
// the way gnomuschess scores StrykerJS, Stryker.NET and cargo-mutants: score = detected / viable, where timed-out
// mutants count as detected, mutants that do not compile are left out, and every other mutant, including the ones
// gremlins reports as not covered or skipped, counts as undetected.
//   node scripts/mutation-score.mjs --break 85 reports/mutation/gremlins.json
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const EXIT_BELOW_BREAK = 1;
const EXIT_USAGE = 2;
const EXIT_NO_SCORE = 3;

const DETECTED = new Set(['KILLED', 'TIMED OUT']);
const UNDETECTED = new Set(['LIVED', 'NOT COVERED', 'SKIPPED']);
const NOT_VIABLE = 'NOT VIABLE';

/**
 * The status of each mutant in one parsed gremlins JSON report. An unknown status would otherwise drop out of both
 * counts, so anything that is not one of the statuses above is rejected.
 * @param {unknown} parsed @param {string} source where it came from, for the error
 * @returns {string[]}
 */
export function statusesOf(parsed, source) {
  const files = /** @type {{ files?: unknown }} */ (parsed ?? {}).files;
  if (!Array.isArray(files)) throw new Error(`not a gremlins report (no files list): ${source}`);
  /** @type {string[]} */
  const statuses = [];
  for (const f of files) {
    const { file_name: file, mutations } = /** @type {{ file_name?: unknown, mutations?: unknown }} */ (f ?? {});
    if (typeof file !== 'string' || !Array.isArray(mutations)) throw new Error(`malformed file entry: ${source}`);
    for (const m of mutations) {
      const { status } = /** @type {{ status?: unknown }} */ (m ?? {});
      if (typeof status !== 'string' || !(DETECTED.has(status) || UNDETECTED.has(status) || status === NOT_VIABLE)) {
        throw new Error(`unknown mutant status ${JSON.stringify(status)} in ${file}: ${source}`);
      }
      statuses.push(status);
    }
  }
  return statuses;
}

/** @param {string[]} statuses */
export function mutationScore(statuses) {
  const detected = statuses.filter(s => DETECTED.has(s)).length;
  const viable = statuses.filter(s => s !== NOT_VIABLE).length;
  if (viable === 0) throw new Error('no viable mutants: nothing was tested');
  return { detected, viable, percent: (detected / viable) * 100 };
}

/** @param {string} file */
const readStatuses = file => statusesOf(JSON.parse(readFileSync(file, 'utf8')), file);

/** @param {string[]} args */
function main(args) {
  const [flag, breakText, ...files] = args;
  const breakAt = Number(breakText);
  if (flag !== '--break' || !/^\d+(\.\d+)?$/.test(breakText ?? '') || breakAt > 100 || files.length === 0) {
    console.error('usage: mutation-score.mjs --break PERCENT gremlins.json [gremlins.json...]');
    return EXIT_USAGE;
  }
  let score;
  try {
    score = mutationScore(files.flatMap(readStatuses));
  } catch (error) {
    console.error(`mutation score unavailable: ${/** @type {Error} */ (error).message}`);
    return EXIT_NO_SCORE;
  }
  const { detected, viable, percent } = score;
  if (percent < breakAt) {
    console.error(`mutation score ${percent.toFixed(2)}% is below the break threshold of ${breakAt}%`);
    return EXIT_BELOW_BREAK;
  }
  const report = `mutation score ${percent.toFixed(2)}% (${detected} of ${viable} viable mutants detected)`;
  console.log(`${report}, break at ${breakAt}%`);
  return 0;
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) process.exitCode = main(process.argv.slice(2));
