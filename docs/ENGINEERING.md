# Engineering standards

This is the bar every change to solar is held to, the workflow used to meet it, and the CI gates that enforce
it. [AISDLC.md](AISDLC.md) describes the same pipeline from the point of view of change control.

## Standards

**The published numbers are reproducible.** Every accuracy figure in the README and [ACCURACY.md](ACCURACY.md) comes
from `go run ./internal/accuracy` over the raw JPL Horizons and USNO responses in `internal/accuracy/testdata/`.
Each file must match its byte size in `manifest.json` (`TestManifestProvenance`,
`TestReadCachedRejectsSizeMismatch`), and the thresholds are asserted by `TestPositionAccuracyAbove5Deg` and
`TestRiseSetWithin60s` in `internal/accuracy/accuracy_test.go`.

**The README's library snippets are tested code.** They are copies of the `Example` functions in
`example_test.go`, whose `// Output:` blocks `go test` checks.

**Input is any instant, place and zone.** `FuzzDayEvents` (`events_test.go`) feeds `DayEvents` instants from 1800 to
2200, any latitude and longitude, and zones with unusual histories (a 48 h day, deleted and skipped days, 30 min and
2 h DST). Every event must lie in the local day, `DayLength` must fit in it, and the polar flags must agree with
sunrise and sunset. The CLI treats its flags as hostile: NaN, Inf, out-of-range values and stray arguments are
rejected (`TestErrors`, `TestEveryCommandRejectsBadInput` in `cmd/sun/main_test.go`).

**`DayEvents` allocates only on local days longer than 26 h.** Asserted on every OS CI tests on, because escape
analysis differs by platform (`TestDayEventsDoesNotAllocate`, `TestDayEventsAllocatesOnlyPast26Hours`).

**Warnings are errors, everywhere.**

| Language | Gate |
|---|---|
| Go | `gofmt -l` empty; `go vet` for Linux, macOS and Windows; `staticcheck` (also clean under `-checks all`); lines of at most 120 columns |
| CI gate scripts (JavaScript) | `node --test` of `scripts/ci/*.test.mjs` and `scripts/*.test.mjs`; `// @ts-check` in every script |

The 120-column limit for languages whose formatter does not wrap (C#, Go, C++, Rust, Swift) is
`scripts/ci/check-line-length.mjs`. It counts code points, and a tab out to the next stop of 4.

A warning is fixed at its cause. There are no suppressions.

**Go is pinned.** CI installs Go 1.27.4 exactly, and `staticcheck` (v0.8.2, which is 2026.2.2) and `govulncheck`
(v1.10.0) at fixed versions, so a new release cannot change a result without a commit that says so. The test suite
also runs on Go 1.23.12, the last patch of Go 1.23, the oldest minor release `go.mod` (`go 1.23`) allows, so the
README's "Go 1.23 or newer" is checked.

**Coverage floors are hard gates.** A run below its floor fails CI, on each of Linux, macOS and Windows. Every
floor is 100% and is never lowered to make a change pass.

| Code | Floor | Tool |
|---|---|---|
| library (`github.com/agentic-work/solar`) | 100% of statements | `go test -coverprofile`, `scripts/check-coverage.sh` |
| CLI (`cmd/sun`) | 100% of statements | the same |
| accuracy harness (`internal/accuracy`) | 100% of statements | the same |
| `examples/` | none: each program is run in CI (`5 build and test (CLI, examples, accuracy report)`) | |

Go has no coverage pragma, and none is needed: there are no inline exclusions. A statement no test can reach is
dead and is deleted, with the proof in the change; the deletions so far are listed under
[Dead code removed](#dead-code-removed). The `main` functions are covered too: each calls a package variable
`exit` (`os.Exit` in production), which the tests replace.

**Mutation testing is a hard gate.** `scripts/check-mutation.sh` runs gremlins v0.7.0 with every mutator it has,
including the six that are off by default, over the library, `cmd/sun` and `internal/accuracy`, and runs each
package's tests against each mutant. `scripts/mutation-score.mjs` scores the run the way gnomuschess scores
StrykerJS, Stryker.NET and cargo-mutants: detected / viable, where a timed-out mutant counts as detected, a mutant
that does not compile is left out, and a mutant gremlins reports as not covered or skipped counts as undetected.
It fails below 85%. This is stricter than gremlins' own "efficacy", which leaves not-covered mutants out.

| Run | Killed | Timed out | Lived | Not covered | Score (gate) | gremlins efficacy |
|---|---:|---:|---:|---:|---:|---:|
| before this gate (same tests as the 99.0 / 98.1 / 78.2% floors) | 611 | 10 | 161 | 56 | 74.11% | 79.15% |
| when the floor was set | 697 | 12 | 80 | 34 | 86.15% | 89.70% |

All 34 not-covered mutants are in `const` and package-level `var` initializers (`deg2rad`, the event thresholds,
`scanStep`, the accuracy `sites` table, `liveFetcher`). Go records no coverage for initializers, so gremlins
never runs those mutants; the gate counts them against the score anyway.

**Tests are specifications.** A test name states one behaviour. Arrange, act, assert. Tables where the behaviour
is a table. No sleeps for ordering, no dependence on test order, fixed seeds for every random source. Tests never
touch the network.

**A test must be able to fail.** A new test is seen failing first, against missing behaviour or a deliberately
broken implementation. Mutation testing checks the same thing at scale.

**Code reads as if one careful person wrote it.** Names say what a thing is. Functions do one job. Comments
explain why, an invariant or a non-obvious decision, never what the next line does. No dead code, no speculative
abstraction. Errors are handled where they cross a boundary and never swallowed; a magic number gets a named
constant.

## Workflow: red, green, refactor

1. **Red.** Write the test that states the behaviour, or that reproduces the bug. Run it and read the failure: it
   must fail for the reason you expect.
2. **Green.** Make the smallest change that passes it. Run the whole suite.
3. **Refactor.** Improve names and structure with every test green. A refactor changes no observable behaviour.
4. **Prove the test.** Break the code you just wrote (flip a comparison, drop a branch) and watch the test fail.

Every bug fix lands with the regression test that reproduced it.

## Commands

From the repository root, POSIX shell (Git Bash on Windows). CI runs the same commands
(`.github/workflows/aisdlc.yml`).

| Area | Command |
|---|---|
| Tests and coverage floors | `bash scripts/check-coverage.sh` (CI adds `-race` on Linux and macOS) |
| Mutation testing | `bash scripts/check-mutation.sh` (about 4 min on 16 cores; the report is in `reports/mutation/`) |
| Format | `test -z "$(gofmt -l .)"` |
| Vet | `go vet ./... && GOOS=darwin go vet ./... && GOOS=windows go vet ./...` |
| Static analysis | `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...` |
| Module checksums | `go mod verify` |
| Known vulnerabilities | `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` |
| Fuzz smoke | `go test -run='^$' -fuzz='^FuzzDayEvents$' -fuzztime=30s .` |
| Go floor | `go test -count=1 ./...` under Go 1.23.12 (`GOTOOLCHAIN=go1.23.12` downloads it) |
| CLI, examples, accuracy | `go run ./cmd/sun day --lat 39.74 --lon -104.99 --date 2026-06-21 --tz America/Denver`; `for d in examples/*/; do go run ./$d > /dev/null; done`; `go run ./internal/accuracy` |
| CI gate scripts | `node --test --test-timeout=30000 "scripts/ci/*.test.mjs" "scripts/*.test.mjs"`; `node scripts/ci/check-agent-content.mjs`; `node scripts/ci/check-line-length.mjs` |

`make lint`, `make test`, `make coverage`, `make mutation` and `make accuracy` wrap the Go rows for convenience.

## Gates

`aisdlc.yml` runs on every pull request and every push to `main`. Its last job, **6 release gate**, fails unless
every stage passed, so it is the one check to require on `main`.

| Stage | Job | What fails it |
|---|---|---|
| 1 intake | `1 intake (change record)` | PR description without Intent, AI assistance, Risk or Test evidence |
| 2 policy | `2 policy (agent content + hidden text)` | instructions aimed at AI readers; hidden or bidi characters; a missing AI-facing file |
| 3 secret scan | `3 secret scan` | a secret anywhere in history (gitleaks) |
| 4 supply chain | `4 supply chain` | `go mod verify` failing; a known vulnerability `govulncheck` finds reachable; a high-severity dependency added in a PR |
| 5 build and test | `5 build and test (lint)` | a gate script or mutation-score script test failing; a Go line over 120 columns; a `gofmt`, `go vet` or `staticcheck` finding |
| 5 build and test | `5 build and test (<os>)`, Linux, macOS and Windows | a failed build or test, an `Example` output or accuracy threshold missed, a data race (Linux, macOS), a coverage floor missed |
| 5 build and test | `5 build and test (Go 1.23 floor)` | a test failing on Go 1.23, the oldest minor release `go.mod` allows |
| 5 build and test | `5 build and test (fuzz smoke, 30 s)` | `FuzzDayEvents` finding an input that breaks a day's invariants |
| 5 build and test | `5 build and test (mutation, gremlins)` | a mutation score below 85% (`scripts/check-mutation.sh`); the report is uploaded as an artifact |
| 5 build and test | `5 build and test (CLI, examples, accuracy report)` | a cross-compile, CLI smoke run, example program or the accuracy report failing |
| 6 release gate | `6 release gate` | any stage above that did not succeed |

Every checkout uses `persist-credentials: false`, every job has a timeout, and the workflow token is read-only.
Every action is pinned to a full commit SHA with its tag in a comment, and the gitleaks image is pinned by digest.

## Repo-specific additions

These files differ from the shared template on purpose:

- **`.gitattributes`** adds `internal/accuracy/testdata/** -text`: the cached Horizons and USNO responses must
  match their byte sizes in `manifest.json` (`TestManifestProvenance`), so git must never rewrite their line
  endings.
- **`.gitignore`** ignores per-tool agent files and directories as a whole (its last block), where the template
  ignores only one settings file inside such a directory. The repository's guide for coding agents is
  `AGENTS.md`, which names no tool; a per-tool file was once committed beside it and has been removed. It also
  adds a block for Go, after the template's entries:
  - `/sun` and `/sun.exe`: the binary `go build ./cmd/sun` writes to the repository root (`make build` writes to
    `bin/`, which the template already ignores).
  - `*.test`: test binaries from `go test -c` and from profiling runs.
  - `*.out`: coverage and CPU profiles written with `-coverprofile` or `-cpuprofile` outside `coverage/`.
  - `*.geojson`: the files `sun night > night.geojson` and `go run ./examples/night-geojson > night.geojson`
    write, as their usage comments show.
- **`scripts/check-coverage.sh`, `scripts/check-mutation.sh`, `scripts/mutation-score.mjs` and its test** are this
  repository's own scripts. They sit in `scripts/`, not `scripts/ci/`, so `scripts/ci/` stays byte-identical to
  the template.

`.editorconfig` and `.github/pull_request_template.md` are the template's, unchanged.

## Gaps

What this repository does not do yet, stated so nobody has to discover it:

- **`examples/` have no tests.** CI runs each program and checks it exits 0, not what it prints.
- **80 mutants live.** Most are equivalent: a slice capacity hint (`make(..., 0, n+2)` to `n-2`), `<` against
  `<=` between floats that are never equal, or a `continue` inside a `switch` turned into `break`, which in Go
  leaves only the `switch`. The rest change results by less than the tests' tolerances, mainly the smallest
  coefficients of the Meeus series in `sunEphemeris`: killing those honestly needs reference positions far from
  2026 (1800 or 2200), where the higher-order terms grow, and the cached Horizons data covers 2026 only.
- **`go test -fuzz` runs for 30 s per change**, not continuously.
- **Not validated outside 2026.** The algorithm is intended for 1800-2200 (see [ACCURACY.md](ACCURACY.md)); the
  fuzz target checks coherence over that range, not accuracy.
- **No release automation.** Versions are tags; there are no built binaries or build provenance.

## Dead code removed

Statements no input can reach were deleted rather than excluded:

- `solar.go`, `Compute`: `if ha < -180 { ha += 360 }`. `tst` is `math.Mod(x, 1440)`, which lies in (-1440, 1440),
  plus 1440 when negative, so `tst >= 0` (rounding is monotonic, and -1440 + 1440 is exactly 0); `ha = tst/4 - 180`
  is then at least -180. NaN fails every comparison, so it never took the branch either.
- `geometry.go`, `clipX`: the clamp of a shifted longitude to +/-180. A night cap that `nightCap` handles contains
  no pole, so its ring spans less than 360 deg of longitude and starts in [-180, 180]. Every point kept for a shift
  of -360 is in [180, 540), and every point kept for +360 is in (-540, -180]; by Sterbenz's lemma each of those
  subtractions is exact, so no result passes 180. `TestNightPolygonGrid`, `TestNightPolygonExactEquinox` and
  `TestNightPolygonSplitsAtAntimeridian` assert every vertex lies in [-180, 180].
- `internal/accuracy`, `transitHA0`: `if est.IsZero() { return est }`. `est` is `DayEvents(...).SolarNoon`, which
  `DayEvents` always sets, in polar night too. The whole function went later: it searched for hour angle 0
  around `SolarNoon`, and `SolarNoon` is now that instant.
- `internal/accuracy`, `fetchAll`: the error check after `json.MarshalIndent` of a slice of string and int fields,
  which cannot fail. The manifest is now written by `writeManifest` through a `json.Encoder`, whose error is the
  write error.

One statement that looked dead was not: `geometry.go` `nightSweep` set `s = -1` (or `+1`) instead of `sin h / R`
when the meridian amplitude `R` was below 1e-12. That happens within 6e-11 deg of an equinox, about 12 us either
side of it, on the meridians 90 deg from the subsolar point, and the shortcut put the night boundary at a pole
where it belongs at about -7.7 deg. `R` is never 0 (it includes `cos d` times the cosine of a float, which is never
exactly 0), so the shortcut was removed; `TestNightSweepDegenerateMeridianOnContour` failed before and passes after.

## Owner steps

These need repository or account settings, so they are not in the workflows:

- **GitHub Actions must be able to run.** CI runs on GitHub-hosted runners only. If the account's Actions are
  blocked (a billing problem or a spending limit of zero), restore billing or raise the limit under
  Settings > Billing; no workflow change works around it.
- **Require `6 release gate`** on `main` in a ruleset, and block force pushes.
- **Private vulnerability reporting**: turn it on under Settings > Security, so the button SECURITY.md names exists.
- **OpenSSF Scorecard.** If `ossf/scorecard-action` is not on the action allowlist, allow it at a pinned SHA and
  run it weekly with `publish_results: true` and `security-events: write`.
- **Dependabot version updates** need a `.github/dependabot.yml` for the gomod and github-actions ecosystems.
- **OpenSSF Best Practices badge**: apply at bestpractices.dev.
