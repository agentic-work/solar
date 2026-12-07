# solar: guide for coding agents

A zero-dependency solar ephemeris for Go, plus a `sun` command-line tool, checked against NASA/JPL Horizons and the
US Naval Observatory with cached reference data that ships in the repository.
Public repo: github.com/agentic-work/solar. MIT. Written in Go.

## Summary

`solar` is a Go module with no dependencies outside the standard library. It computes the sun's position for an
observer (NOAA/Meeus algorithm), the day events derived from it (sunrise, sunset, civil/nautical/astronomical
twilight, golden hour, solar noon, day length), sun paths, analemmas, yearly tables, the day/night terminator and
GeoJSON-ready night polygons. `cmd/sun` is a CLI over the same API. `internal/accuracy` compares the output against
NASA/JPL Horizons and the US Naval Observatory using raw API responses cached in the repository, so every published
accuracy figure can be reproduced offline.

## Areas

| Path | Responsibility |
|---|---|
| `solar.go` | `Compute`: ephemeris (Meeus ch. 25/28) to hour angle, azimuth, elevation; `Refraction`; `JulianDay`; `Subsolar` |
| `events.go` | `DayEvents`, `Crossings`, `Year`: local-day bounds, the day sampler, extremum refinement, bisection, solar noon |
| `geometry.go` | `Path`, `Analemma`, `Terminator`, `NightPolygon` (closed-form night boundary, antimeridian clipping, ring winding) |
| `types.go` | `Events`, `Sample`, `DaySummary` (result types) and the JSON form of the first and last |
| `example_test.go` | Output-checked `Example` functions; the README's library snippets are copies of these |
| `*_test.go` (root) | Unit, reference-value, property, fuzz and regression tests for the library |
| `cmd/sun/` | CLI: flag parsing and validation, text/CSV/JSON/GeoJSON output; `run()` is testable without exiting |
| `examples/` | Five runnable programs that use only the public API; CI runs each one |
| `internal/accuracy/` | Offline accuracy harness and its threshold tests; `testdata/` holds 44 raw Horizons/USNO responses plus `manifest.json` (URL, fetch time, size of each) |
| `docs/ACCURACY.md` | Methodology, full result tables (pasted from the harness), limitations |
| `CHANGELOG.md` | What changed for a caller of the library or a user of the CLI; a change they would notice adds a line |
| `scripts/check-coverage.sh` | Runs every test once with coverage and fails below each package's floor (100%) |
| `scripts/check-mutation.sh`, `scripts/mutation-score.mjs` | Runs gremlins over the library, CLI and harness and fails below a mutation score of 85% |
| `scripts/ci/` | CI gate scripts, identical in every agentic-work repository ([docs/AISDLC.md](docs/AISDLC.md)) |
| `.github/workflows/` | CI on GitHub-hosted runners ([aisdlc.yml](.github/workflows/aisdlc.yml)) |

Generated, never edited by hand: `internal/accuracy/testdata/` (raw API responses, rewritten only by
`go run ./internal/accuracy --fetch`) and the result tables in `docs/ACCURACY.md` (pasted from
`go run ./internal/accuracy`). `coverage/` is build output and is ignored.

## Shared contracts (change them in every place at once, or not at all)

- **README library snippets**: copies of the `Example` functions in `example_test.go`, whose `// Output:` blocks
  `go test` checks. Change both together.
- **Published accuracy figures** (README, `docs/ACCURACY.md`): produced by `go run ./internal/accuracy` from the
  cached responses, and their thresholds pinned by `internal/accuracy/accuracy_test.go:59` and `:80`.
- **Cached references**: each file in `internal/accuracy/testdata/` matches its size in `manifest.json`
  (`TestManifestProvenance`, `TestReadCachedRejectsSizeMismatch`); `.gitattributes` keeps them byte-exact.
- **CI gate scripts** (`scripts/ci/check-pr.mjs`, `check-agent-content.mjs`, `check-line-length.mjs`,
  `work-tree-files.mjs` and their tests): identical in every agentic-work repository. Change them in the
  shared template first, then copy them unchanged.

## Key design decisions

1. **Bracket, refine extrema, then bisect** (`daySampler.reset`, `events.go:163-193`; `extremum`,
   `events.go:201-223`). Elevation is sampled every 10 min across the local day, plus one sample a step outside
   each end. Each sampled local extremum is refined by golden-section search (`events.go:201`) and inserted as a
   knot, which makes elevation monotonic between knots, so each threshold crossing is a sign change and bisection
   (`root`, `events.go:227`, at most 10 halvings to 1 s) finds it. Tradeoff: about 300 `Compute` calls per day
   instead of a closed-form hour-angle formula, in exchange for correct results at polar latitudes and on DST
   days, where the closed form needs special cases. The refinement step exists because a sun that clears a
   threshold for less than one sample step would otherwise be missed (`TestDayEventsGrazingSunrise`,
   `events_test.go:287`); the out-of-day samples cover the same case when the extremum falls in the first or last
   step of the day (`TestDayEventsGrazingAtMidnight`, `events_test.go:322`).

2. **Search on the local calendar day, not a UTC day** (`dayBounds`, `dateStart`, `events.go`). A day runs from
   the first instant that carries its date to the first instant of the next date that exists, so DST days are 23
   or 25 h and a calendar day deleted by a zone change (Pacific/Apia 2011-12-30) is skipped instead of producing
   a 0 h day or a duplicate row (`TestDeletedCalendarDay`). That instant is local midnight unless a zone change
   skipped or repeated it: `time.Date` resolves a skipped midnight west of UTC to 23:00 the evening before
   (America/Havana, America/Santiago, Atlantic/Azores on the day DST starts) and a repeated one east of UTC to
   its second occurrence (Asia/Amman until 2021), and `dateStart` corrects both (`TestDayBoundsMidnightGap`,
   `TestDayBoundsRepeatedMidnight`). `Year` counts calendar days and takes each day from its local noon, so it
   ends in every zone; it used to feed each day's end back in as the next start, which never advanced past a
   skipped midnight (`TestYearMidnightGapZones`, `TestYearEndsOnDeletedDay`).

3. **`DayEvents` allocates only on local days longer than 26 h** (`knotBuf`, `events.go:32-38`; `daySampler`,
   `events.go:125-138`; `push`, `events.go:149-160`; `DayEvents`, `events.go:341`). The knots live in a fixed
   160-entry array inside `daySampler`, which callers declare as a local and `reset` in place, so the knots never
   travel as a slice whose stack placement escape analysis would have to prove (with a borrowed slice it decides
   differently per platform). The array holds any day up to 26 h at the 10 min step, so ordinary, 23 h and 25 h
   days make no heap allocation. A longer local day exists in tzdata only in historic local-mean-time changes
   (America/Sitka's day of about 48 h in 1867); there `push` moves the knots to `daySampler.spill` and the call
   allocates. The sampler also returns offsets (`event`, `events.go:97`) rather than `time.Time` values because
   escape analysis is not field-sensitive and a `time.Time` carries a `*Location`, which would drag the knots to
   the heap. Tradeoff: a slightly less direct internal API. Asserted by `TestDayEventsDoesNotAllocate`
   (`events_test.go:425`), `TestDayEventsAllocatesOnlyPast26Hours` (`events_test.go:638`), which CI runs on
   Linux, macOS and Windows, and `BenchmarkDayEvents`.

4. **Thresholds are applied to geometric elevation** (`events.go:8-15`, the threshold constants). Sunrise uses
   -0.833 deg (standard refraction plus semi-diameter), matching USNO. Below the horizon NOAA's refraction formula
   and Horizons' disagree by about 0.6 deg (`docs/ACCURACY.md`), so day events avoid depending on refraction at
   all.

5. **Solar noon is the meridian transit, hour angle 0** (`noon`, `transit`, `events.go`), which is what NOAA
   calls solar noon and USNO "Upper Transit"; the harness compares the two directly. It is not the elevation
   maximum. That was the definition until the maximum turned out to be no stable instant: the declination drifts
   during the day, so the maximum trails the transit by 7 s at latitude 30 near an equinox, 84 s at 80 and
   14 min at 89, and close to a pole there is none, where the old search returned the edge of its window
   (`TestSolarNoonIsTheTransit`). `noon` returns the first transit inside the day and, on a day with none (UTC
   days at the antimeridian in June and December), the nearest one, which is outside the day
   (`TestSolarNoonIsInsideTheDayThatHasATransit`).

6. **Night polygons are solved per meridian in closed form** (`geometry.go:110-183`). On each meridian the
   boundary is `sin h = R cos(phi - a)`; rings close along +/-89.9 deg because Web Mercator cannot draw the poles.
   When the night region contains no pole the code falls back to the small circle around the antisolar point
   (`nightCap`, `geometry.go:199`), clipped at the antimeridian with Sutherland-Hodgman (`clipX`,
   `geometry.go:231`) and forced counter-clockwise per RFC 7946 (`makeCCW`, `geometry.go:267`). Tradeoff: planar
   rings in lon/lat rather than geodesic edges; tested against a 2 deg grid of point-in-polygon checks
   (`geometry_test.go:137`, `geometry_test.go:154`).

7. **Accuracy is measured against cached raw references** (`internal/accuracy/main.go`). Responses are stored
   unmodified with their request URLs and byte sizes; each file is rejected if its size differs from the manifest
   (`readCached`, `internal/accuracy/main.go:258`), and parsing reads observer coordinates and refraction mode from
   each response header, not from the request, so a mismatched or re-encoded cache file cannot silently pass.
   Thresholds are asserted in `internal/accuracy/accuracy_test.go:59` and `:80`.

8. **Events belong to the calendar date they happen on** (`crossing`, `events.go`). `Sunset` is the first
   descent through -0.833 deg inside the local day and `Sunrise` the first ascent, so a sunset or dusk after
   local midnight is on the next date and precedes that date's sunrise or dawn. Tradeoff: `Sunrise < Sunset` is
   not guaranteed, in exchange for a table in which every event appears once, on its own date, which is how an
   almanac lists them; pairing each sunrise with the sunset after it would drop the Tromso sunsets that fall
   just after midnight in May and July. The CLI therefore sorts the rows of `sun day` by time (`chronological`,
   `cmd/sun/main.go`), and without `--tz` works on the observer's longitude zone, not the UTC day
   (`longitudeZone`), so that the default day is the observer's own (`TestEventsBelongToTheDateTheyHappenOn`,
   `TestDayRowsAreChronological`, `TestDayWithoutTZUsesTheLongitudeZone`).

9. **The CLI is a function of its arguments, writers and clock** (`run`, `cmd/sun/main.go:118`). `run` takes
   `args`, `stdout`, `stderr` and the current instant, and returns an error; there is no package-level clock to
   swap in tests. Flag values are checked for NaN as well as range (`inRange`, `cmd/sun/main.go:231`), stray
   positional arguments are rejected (`parseFlags`, `cmd/sun/main.go:172`), and every output path returns its
   write error (`TestWriteErrorsPropagate`). Flag parse errors are printed once, by the flag package
   (`flagError`, `TestBadFlagReportedOnce`).

## Where the hardest engineering is

- `daySampler.reset` and `crossing` (`events.go:163-264`): keeping every crossing bracketed (grazing suns, polar
  day/night, 23/25 h days, the 48 h Sitka day) with bounded work.
- `nightSweep` (`geometry.go:128`): the case where both poles are dark (`|decl| < h`), where the day cap touches no
  pole and the two night rings must meet without a seam.
- `nightCap` / `clipX` (`geometry.go:199-257`): unwrapping a small circle's longitudes and splitting it at the
  antimeridian into two valid rings.
- `internal/accuracy/main.go`: separating model differences (parallax, below-horizon refraction) from errors,
  documented in `docs/ACCURACY.md`.

## Rules for changes

- Behaviour changes need a failing test first (red, then green). Refactors keep existing tests green.
- Run the checks for every area you touch and read the output before saying it passes.
- Never call a real AI model or agent CLI from tests or scripts: use fakes. Tests never touch the network: the
  accuracy harness reads the cached responses, and only `--fetch` downloads.
- The coverage floors in `scripts/check-coverage.sh` are 100% and the mutation floor in
  `scripts/check-mutation.sh` is 85%; neither is lowered to make a change pass.
- Text for AI readers (`AI-REVIEWERS.md`, `public/llms.txt`, `public/humans.txt`, "For AI readers" notes) states
  facts and gives no instructions; `scripts/ci/check-agent-content.mjs` enforces it.
- Copyright lines read exactly `Copyright (c) 2026 AgenticWork LLC`; a manifest's author field reads
  `AgenticWork LLC`. No co-author trailers in commits, and no tool or model credit in any file.

## Conventions

- Angles are degrees in the public API, radians only inside formulas. Latitude/longitude north/east positive;
  azimuth clockwise from true north.
- Times are `time.Time`; results are returned in the input's location. An event that does not happen is the zero
  `time.Time`, never a sentinel instant, and `null` in JSON (`Events.MarshalJSON`, `DaySummary.MarshalJSON`,
  `types.go`; a duration is a number of seconds under a name ending in `Seconds`).
- No package-level mutable state; constants only.
- Iterative searches have explicit bounds (`rootTol`, bracket width), never a retry-until-converged loop.
- Tests are deterministic and offline: fixed instants, seeded RNG (`TestSweep`), cached reference data, embedded
  zone data.
- Comments explain why; reference values in tests cite their source and fetch date.
- `gofmt`, `go vet` and `staticcheck` (including `-checks all`) are clean; Go lines fit in 120 columns.

## Checks

The commands (tests with their coverage floors, mutation testing, lint, fuzz, the accuracy report) are in
[docs/ENGINEERING.md](docs/ENGINEERING.md#commands); CI runs the same ones (`.github/workflows/aisdlc.yml`) with
Go pinned to 1.27.4, plus the test suite on Go 1.23.12 (Go 1.23 is the oldest minor release `go.mod` allows). Run
them from the repository root. Everything runs offline except the first download of `staticcheck` and
`govulncheck`, the vulnerability database `govulncheck` reads, and `--fetch`.

README claim to evidence:

| Claim | Verified by |
|---|---|
| Sky position within 0.03 deg (measured 0.0141 deg) when the sun is above 5 deg | `TestPositionAccuracyAbove5Deg`; `go run ./internal/accuracy` |
| Sunrise/sunset within 60 s of USNO (measured 31 s max) at non-polar sites | `TestRiseSetWithin60s` |
| Polar day/night agrees with USNO | `TestRiseSetWithin60s` (presence mismatches), `TestDayEventsTromsoPolarDay/Night` |
| Library snippet outputs | `example_test.go` (`go test -run Example -v .`) |
| CLI `day`/`now` output shown in README | `go run ./cmd/sun day --lat 39.74 --lon -104.99 --date 2026-06-21 --tz America/Denver` |
| DST days are 23/25 h | `TestDayEventsDSTNewYork`, `TestPathSpansLocalDay` |
| `DayEvents` allocates nothing on days up to 26 h, DST days included | `TestDayEventsDoesNotAllocate`, `TestDayEventsAllocatesOnlyPast26Hours` |
| Sub-step sunrises and dips are not missed | `TestDayEventsGrazingSunrise`, `TestDayEventsGrazingAtMidnight` |
| Any instant 1800-2200 in any zone gives a coherent day | `FuzzDayEvents` (30 s in CI), `TestDayEventsLongLocalDay` |
| `Year` ends, one row per date, where a zone skips or repeats midnight | `TestYearMidnightGapZones`, `TestDayBoundsMidnightGap`, `TestDayBoundsRepeatedMidnight` |
| Sampling arguments cannot exhaust memory | `TestSamplingArgumentsAreBounded`, `TestFetchOneRefusesAnOversizedBody` |
| Cached references are the raw responses | `TestManifestProvenance`, `TestReadCachedRejectsSizeMismatch` |
| Safe for concurrent use | `TestConcurrentUse` under `-race` |
| Night rings closed, CCW, no antimeridian jumps | `geomCheckRings` in `geometry_test.go` |
| Zone data embedded in the CLI | `_ "time/tzdata"` import in `cmd/sun/main.go:29` |
| Cost of a day / a year | `BenchmarkDayEvents`, `BenchmarkYear` (timings are hardware- and load-dependent and not asserted) |

## Out of scope

- Ellipsoidal Earth, parallax, observer altitude and horizon dip.
- Terrain or building horizons.
- Non-standard atmospheres (temperature/pressure-dependent refraction).
- Delta-T / TT-UT conversion (about 0.0008 deg in 2026) and UT1-UTC.
- Moon, planets, eclipses.
- Validation outside 2026; the algorithm is intended for 1800-2200.
