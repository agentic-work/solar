# solar

[![aisdlc](https://github.com/agentic-work/solar/actions/workflows/aisdlc.yml/badge.svg)](https://github.com/agentic-work/solar/actions/workflows/aisdlc.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/agentic-work/solar.svg)](https://pkg.go.dev/github.com/agentic-work/solar)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Built by **gnomus.ai** (AgenticWork LLC), which builds governed agentic AI platforms ([gnomus.ai](https://gnomus.ai)).

A zero-dependency solar ephemeris for Go, plus a `sun` command-line tool.

Given a place and a time, `solar` tells you where the sun is (azimuth,
elevation, declination, equation of time, subsolar point), when it rises and
sets, when each twilight and golden hour starts and ends, how long the day is,
the sun's path across the sky, the analemma, a full-year daylight table, and
the day/night terminator as GeoJSON-ready polygons.

It is checked against **NASA/JPL Horizons** (DE441) and the **US Naval
Observatory**, using cached reference data that ships with the repo so anyone
can rerun the comparison offline:

| Claim | Measured (2026, 6 sites, 804 Horizons rows, 40 USNO events) |
|---|---|
| Sun sky position, sun more than 5° up | max 0.0141° error (about 1/37 of the sun's disk) |
| Sunrise / sunset vs USNO, non-polar sites | max 31 s, RMS 17 s (USNO rounds to the minute) |
| Polar day / polar night (Tromsø, solstices) | agrees with USNO |

Full methodology and per-site tables are in [docs/ACCURACY.md](docs/ACCURACY.md).

## What this project shows

- **Accuracy proved against authoritative sources, offline.** 44 raw JPL Horizons and USNO responses ship with the
  repo; `go test ./internal/accuracy` asserts the thresholds above and `go run ./internal/accuracy` regenerates
  every table in [docs/ACCURACY.md](docs/ACCURACY.md).
- **The awkward edges are tested, not assumed.** Polar day and night, 23 and 25 h DST days, a calendar day deleted
  by a zone change, a 48 h local day from 1867, and a fuzz target over zone histories from 1800 to 2200
  (`events_test.go`).
- **No allocation in the hot path.** `DayEvents` makes no heap allocation on any local day up to 26 h, asserted on
  Linux, macOS and Windows (`TestDayEventsDoesNotAllocate`, `TestDayEventsAllocatesOnlyPast26Hours`).
- **Gated on every change.** CI runs Go inside a gated AI SDLC: change records, agent-content policy, a secret
  scan, supply-chain checks, build and test, one release gate ([docs/AISDLC.md](docs/AISDLC.md)).

## Quality

The `aisdlc` workflow above runs one gate, **6 release gate**, on every pull request, and it fails if any of this
slips ([docs/ENGINEERING.md](docs/ENGINEERING.md) has the full table and the commands):

| Gate | Holds |
|---|---|
| Tests | Linux, macOS and Windows on Go 1.27.4 (race detector on Linux and macOS), plus Go 1.23.12 (Go 1.23 is the oldest `go.mod` allows); a 30 s fuzz run of `DayEvents` |
| Coverage | 100% of statements in the library, `cmd/sun` and `internal/accuracy`, with nothing excluded |
| Mutation | gremlins, every mutator on, over the library, the CLI and the accuracy harness: fails below a score of 85% (detected / viable; mutants no test reaches count as undetected) |
| Warnings | zero, as errors: `gofmt -l`, `go vet` for Linux, macOS and Windows, `staticcheck`; Go lines of at most 120 columns |
| Policy | text for AI readers states facts only; no hidden or bidi characters in any file; no secret in history |
| Supply chain | `go mod verify`, `govulncheck`, SHA-pinned actions, dependency review, an SBOM per run |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).

## Why it exists

I needed sun positions and day events for a 3D Earth / sun-tracking desktop
app, and wanted three things the usual options don't give together: no
dependencies (no cgo, no data files, no network), correct behaviour at the
awkward edges (polar day and night, DST days that are 23 or 25 hours long, the
sun passing through the zenith at the equator, a night polygon that crosses
the antimeridian), and numbers I could *prove* against an authoritative source
rather than eyeball. This is that engine, pulled out of the app as a library
and a CLI.

## Install

Library:

```sh
go get github.com/agentic-work/solar
```

CLI:

```sh
go install github.com/agentic-work/solar/cmd/sun@latest
```

Requires Go 1.23 or newer. The module imports only the standard library.

## Quick start

```go
package main

import (
	"fmt"
	"time"

	"github.com/agentic-work/solar"
)

func main() {
	denver, _ := time.LoadLocation("America/Denver")

	// Where is the sun right now?
	p := solar.Compute(time.Now(), 39.74, -104.99)
	fmt.Printf("azimuth %.1f°, elevation %.1f°\n", p.Azimuth, p.Elevation)

	// Sunrise and sunset today, in Denver time.
	ev := solar.DayEvents(time.Now().In(denver), 39.74, -104.99)
	fmt.Println("sunrise", ev.Sunrise.Format("15:04"), "sunset", ev.Sunset.Format("15:04"))
}
```

## Library examples

Every example below is also a compiled, output-checked Go example in
[example_test.go](example_test.go), so the outputs shown are what the code
really prints (`go test -run Example -v`).

### Sun position at an instant

```go
t := time.Date(2026, 6, 21, 18, 0, 0, 0, time.UTC)
p := solar.Compute(t, 39.74, -104.99) // Denver
fmt.Printf("azimuth %.2f°, elevation %.2f°\n", p.Azimuth, p.Elevation)
fmt.Printf("declination %.3f°, equation of time %.2f min\n", p.Declination, p.EquationOfTime)
// azimuth 136.70°, elevation 69.12°
// declination 23.438°, equation of time -1.88 min
```

`Position` also carries `GeometricElevation` (no refraction), `Zenith`,
`RightAscension`, `HourAngle`, `SubsolarLat/Lon`, `DistanceAU` and the
obliquity of the ecliptic at that instant. It is JSON-tagged, so you can return
it straight from an HTTP handler.

### Sunrise, sunset, twilight and solar noon

```go
london, _ := time.LoadLocation("Europe/London")
ev := solar.DayEvents(time.Date(2026, 12, 21, 12, 0, 0, 0, london), 51.5074, -0.1278)
fmt.Println("sunrise   ", ev.Sunrise.Format("15:04:05"))
fmt.Println("solar noon", ev.SolarNoon.Format("15:04:05"))
fmt.Println("sunset    ", ev.Sunset.Format("15:04:05"))
fmt.Println("day length", ev.DayLength.Round(time.Minute))
// sunrise    08:03:44
// solar noon 11:58:35
// sunset     15:53:25
// day length 7h50m0s
```

The local calendar day is taken from the `time.Time`'s own location, and every
returned time is in that location. Any instant inside the day selects it. Noon
is the safe one to build: a zone that starts DST at midnight (Cuba, mainland
Chile, the Azores) has no midnight that day, and `time.Date` resolves it to
23:00 on the day before. `Events` also has `CivilDawn/Dusk` (−6°),
`NauticalDawn/Dusk` (−12°), `AstroDawn/Dusk` (−18°), `GoldenAM`/`GoldenPM`
(+6°), `NoonElevation` and `NoonAzimuth`. `SolarNoon` is the meridian transit
(hour angle 0), so `NoonAzimuth` is due south or due north.

Each event is the first of its kind on that calendar date, as in an almanac.
An evening event that falls after local midnight is therefore on the next
date, ahead of that date's morning events (astronomical dusk at 00:15 and dawn
at 01:37 in London in late May), so do not assume `Sunrise` is before
`Sunset`. `DayLength` is the time the sun is up during the day, whatever the
order.

### Polar day and polar night

```go
oslo, _ := time.LoadLocation("Europe/Oslo")
summer := solar.DayEvents(time.Date(2026, 6, 21, 12, 0, 0, 0, oslo), 69.6492, 18.9553)
winter := solar.DayEvents(time.Date(2026, 12, 21, 12, 0, 0, 0, oslo), 69.6492, 18.9553)
fmt.Println("June: polar day =", summer.PolarDay, "sunrise zero =", summer.Sunrise.IsZero())
fmt.Println("Dec:  polar night =", winter.PolarNight, "day length =", winter.DayLength)
// June: polar day = true sunrise zero = true
// Dec:  polar night = true day length = 0s
```

Events that don't happen are the zero `time.Time`, never a made-up value.
In JSON (`json.Marshal` of an `Events` or a `DaySummary`, and `sun day` or
`sun year` with `--format json`) they are `null`, and the day length is
`dayLengthSeconds`, a number of seconds:

```json
{
  "date": "2026-06-21T00:00:00+02:00",
  "solarNoon": "2026-06-21T12:45:59.514211971+02:00",
  "sunrise": null,
  "sunset": null,
  "dayLengthSeconds": 86400,
  "polarDay": true,
  "polarNight": false
}
```

(Shortened: `civilDawn`, `civilDusk`, `nauticalDawn`, `nauticalDusk`,
`astroDawn`, `astroDusk`, `goldenAmEnd`, `goldenPmStart`, `noonElevation` and
`noonAzimuth` are there too.) `json.Unmarshal` reads the same form back.

### Any elevation threshold

```go
london, _ := time.LoadLocation("Europe/London")
day := time.Date(2026, 9, 1, 12, 0, 0, 0, london)
up6, down6 := solar.Crossings(day, 51.5074, -0.1278, -6)
up4, down4 := solar.Crossings(day, 51.5074, -0.1278, -4)
fmt.Println("morning blue hour", up6.Format("15:04:05"), "-", up4.Format("15:04:05"))
fmt.Println("evening blue hour", down4.Format("15:04:05"), "-", down6.Format("15:04:05"))
// morning blue hour 05:38:01 - 05:51:43
// evening blue hour 20:08:09 - 20:21:47
```

`Crossings` runs the same search as `DayEvents` for an elevation of your
choosing.

### The sun's path across one day

```go
day := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
for _, s := range solar.Path(day, 0, 0, 6*time.Hour) {
	fmt.Printf("%s  az %6.2f  el %6.2f\n", s.Time.Format("15:04"), s.Azimuth, s.Elevation)
}
// 00:00  az 262.75  el -88.09
// 06:00  az  90.14  el  -1.70
// 12:00  az  91.34  el  88.14
// 18:00  az 270.06  el   2.13
// 00:00  az 274.84  el -88.17
```

Samples run from the start of the local day to the start of the next
inclusive, so a DST day yields 23 or 25 hours of samples.

### A year of daylight

```go
denver, _ := time.LoadLocation("America/Denver")
rows := solar.Year(2026, 39.74, -104.99, denver)
long, short := rows[0], rows[0]
for _, r := range rows {
	if r.DayLength > long.DayLength {
		long = r
	}
	if r.DayLength < short.DayLength {
		short = r
	}
}
fmt.Println("longest ", long.Date.Format("2006-01-02"), long.DayLength.Round(time.Minute))
fmt.Println("shortest", short.Date.Format("2006-01-02"), short.DayLength.Round(time.Minute))
// longest  2026-06-20 14h59m0s
// shortest 2026-12-21 9h21m0s
```

A full year is about 110,000 position evaluations, tens of milliseconds on a
desktop CPU; `go test -bench Year .` measures it on yours.

### Analemma

```go
ny, _ := time.LoadLocation("America/New_York")
a := solar.Analemma(2026, 40.71, -74.01, time.Date(2026, 1, 1, 12, 0, 0, 0, ny))
fmt.Println(len(a), "samples") // one per day, all at 12:00 New York wall time
// 365 samples
```

### Night polygon and terminator (GeoJSON-ready)

```go
t := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// Everything where the sun is below -6° (civil twilight has ended).
// Each ring is closed, counter-clockwise, [lon, lat] with lon in [-180, 180],
// and never jumps across the antimeridian, so it renders on Web Mercator and globes.
rings := solar.NightPolygon(t, -6, 180)

// The line where the sun is exactly on the horizon.
line := solar.Terminator(t, 0, 360)

lat, lon := solar.Subsolar(t) // where the sun is overhead
_, _, _, _ = rings, line, lat, lon
```

### Refraction on its own

```go
for _, el := range []float64{0, 5, 30, 89} {
	fmt.Printf("%.0f° -> +%.4f°\n", el, solar.Refraction(el))
}
// 0° -> +0.4819°
// 5° -> +0.1596°
// 30° -> +0.0279°
// 89° -> +0.0000°
```

## The `sun` CLI

```text
$ sun day --lat 39.74 --lon -104.99 --date 2026-06-21 --tz America/Denver
date                2026-06-21 MDT
astronomical dawn   03:29:50
nautical dawn       04:18:03
civil dawn          04:59:29
sunrise             05:32:11
golden hour ends    06:12:46
solar noon          13:01:50  (elevation 73.70°, azimuth 180.00°)
golden hour starts  19:50:55
sunset              20:31:29
civil dusk          21:04:11
nautical dusk       21:45:37
astronomical dusk   22:33:50
day length          14h59m18s
```

```text
$ sun now --lat 39.74 --lon -104.99 --time 2026-06-21T18:00:00Z
time                 2026-06-21T18:00:00Z
observer             39.7400, -104.9900
azimuth              136.695°
elevation            69.116° (refracted)
geometric elevation  69.110°
hour angle           -15.460°
declination          23.4376°
right ascension      90.4185°
equation of time     -1.88 min
subsolar point       23.4376, -89.5303
distance             1.016256 AU
obliquity            23.43813°
```

More commands:

```sh
# Position as JSON (pipe into jq, a dashboard, an LLM tool call...)
sun now --lat 51.4769 --lon 0 --format json

# Sun path every 15 minutes as CSV, for a spreadsheet or plotting
sun path --lat 39.74 --lon -104.99 --date 2026-06-21 --step 15m --tz America/Denver --format csv

# A year of sunrise/sunset inside the Arctic Circle
sun year --lat 69.6492 --lon 18.9553 --year 2026 --tz Europe/Oslo --format csv > tromso-2026.csv

# Analemma at noon local wall time
sun analemma --lat 40.71 --lon -74.01 --year 2026 --clock 12:00 --tz America/New_York --format json

# The night side of the planet as GeoJSON; open it on geojson.io
sun night --time 2026-12-21T12:00:00Z --elev 0 > night.geojson

# Where is the sun overhead?
sun subsolar --time 2026-03-20T14:46:00Z
```

Every command takes `-h`. Times accept RFC 3339 or `YYYY-MM-DDTHH:MM` in
`--tz`; zone data is embedded, so `--tz` works on any OS and in scratch
containers.

Without `--tz`, `day`, `path`, `year` and `analemma` use the whole-hour offset
nearest the longitude (`UTC-7` at 105° W), so the day computed is the
observer's own day; that is local mean time to the hour, not the civil zone,
so pass `--tz` for clock times people there would recognise. `now` uses UTC.
`sun day` lists its rows in the order the events happen: a dusk that falls
after local midnight belongs to the evening before and is listed first.

A date or year outside 1800-2200, the range the algorithm is meant for, still
computes, with one warning line on stderr. `sun version` prints the module
version the binary was built from (`go install ...@v1.2.3` prints `v1.2.3`; a
build from a checkout prints its pseudo-version or commit), which is the
version to quote in a bug report.

## Runnable programs in `examples/`

| Program | What it shows |
|---|---|
| [`examples/sunrise-table`](examples/sunrise-table/main.go) | A week of sunrise/sunset for five cities in their own zones, polar cases included |
| [`examples/solar-panel`](examples/solar-panel/main.go) | Integrates the angle of incidence over a day and golden-section searches for the best fixed panel tilt (prints 39.6° for Denver at the equinox, close to its latitude, as theory predicts) |
| [`examples/photo-planner`](examples/photo-planner/main.go) | Golden-hour and blue-hour windows for a photographer, via `Crossings` |
| [`examples/shadow-length`](examples/shadow-length/main.go) | Length and compass direction of a pole's shadow, hour by hour |
| [`examples/night-geojson`](examples/night-geojson/main.go) | Night plus civil/nautical/astronomical twilight bands as one GeoJSON FeatureCollection |

```sh
go run ./examples/solar-panel -lat 51.5 -lon -0.13 -date 2026-12-21
go run ./examples/photo-planner -lat 36.06 -lon -112.14 -tz America/Phoenix -date 2026-10-10
go run ./examples/night-geojson -time 2026-06-21T00:00:00Z > night.geojson
```

## Architecture

Where each part lives is in [Project layout](#project-layout). Design notes:

- **Ephemeris.** `Compute` implements the NOAA Solar Calculator, which follows
  Meeus, *Astronomical Algorithms* ch. 25 (low-accuracy solar coordinates) and
  ch. 28 (equation of time): mean longitude and anomaly, equation of centre,
  nutation/aberration correction, true obliquity, then hour angle to
  azimuth/elevation on a spherical Earth, plus NOAA's piecewise refraction.
- **Day events are found, not guessed.** `DayEvents` samples geometric
  elevation every 10 minutes across the *local* calendar day (so DST days are
  23 or 25 h), refines every sampled local extremum by golden-section search
  so elevation is monotonic between knots, then bisects each threshold
  crossing (−0.833°, −6°, −12°, −18°, +6°) to 1 s. The extremum step is what
  catches a sun that clears a threshold, or dips below it, for less than one
  sample step (the first and last days of polar night and polar day), even
  within the first or last step of the day. Solar noon is the meridian
  transit (hour angle 0), the same instant at every latitude. The knots live
  in a fixed array inside the sampler,
  which is a stack value, so `DayEvents` makes no heap allocation on any local
  day up to 26 h long, DST days included, on every platform (asserted by tests
  that CI runs on Linux, macOS and Windows). Only a longer local day, which
  tzdata has only in historic local-mean-time changes such as America/Sitka's
  48 h day in 1867, moves the knots to the heap.
- **Polar and calendar edge cases are explicit.** No crossing plus sun above
  the threshold at midnight means polar day (`DayLength` = the whole local
  day); below means polar night (`DayLength` = 0). Missing events are zero
  times. A calendar day deleted by a zone change (Pacific/Apia, 2011-12-30)
  is skipped rather than duplicated, and a day whose midnight a zone change
  skipped starts at the first instant that carries its date (01:00 in Cuba,
  mainland Chile and the Azores on the day DST starts).
- **Night polygons are built analytically.** For each meridian the night
  boundary is solved in closed form (`sin h = R cos(φ − a)`) and the rings are
  closed along a pole clamp at ±89.9° (Web Mercator can't draw ±90°). When the
  night region contains no pole (e.g. an astronomical-twilight band at the
  equinox) it falls back to the small circle around the antisolar point,
  clipped at the antimeridian with Sutherland–Hodgman and forced
  counter-clockwise per RFC 7946.
- **No global state.** Every function is pure; it is safe to call from many
  goroutines.

## Testing

```sh
go test ./...                  # unit tests + output-checked examples + accuracy thresholds
bash scripts/check-coverage.sh # the same, failing below each package's coverage floor
bash scripts/check-mutation.sh # mutation testing (gremlins), failing below a score of 85%
go test -bench . .             # benchmarks
go run ./internal/accuracy     # print the full Horizons/USNO comparison as markdown
make lint                      # gofmt, go vet, staticcheck
```

The library tests cover Meeus's worked example 25.a, the Julian Day (including
dates outside `UnixNano`'s range), seasons, the equation of time, obliquity,
refraction, azimuth conventions, a Horizons spot check, a 100,000-point
randomised range sweep, DST days in New York, polar day and night in Tromsø,
a sunrise that lasts under one sample step, a sub-step dip below the horizon
just after and just before local midnight, the deleted Apia calendar day,
days whose local midnight a zone change skipped or repeated, a year in every
such zone, the meridian transit at the poles and at the antimeridian,
zero allocations in `DayEvents` on days up to 26 h, a 48 h local day, the
equator at equinox, terminator points lying on the elevation contour, night
polygons over a lat/lon grid, antimeridian splitting, the limits on sampling
arguments, and the JSON form of a day with missing events. `FuzzDayEvents`
checks that any instant from 1800 to 2200, at any place, in zones with unusual
histories, gives a coherent day. Statement coverage is 100 % for the library,
the CLI and the accuracy harness, and CI fails below it. CI also runs mutation
testing on every pull request and fails below a score of 85 %.

`internal/accuracy` asserts the published thresholds (sky position < 0.03°
when the sun is more than 5° up; sunrise/sunset ≤ 60 s from USNO; polar flags
match) against 44 cached raw API responses, so CI never touches the network.
`go run ./internal/accuracy --fetch` re-downloads them if you want fresh data.

## Limitations

Standard atmosphere only (real horizon refraction varies by 0.1° or more), a
spherical Earth with no parallax or observer altitude, a sea-level horizon with
no terrain, and ΔT ignored (≈0.0008° in 2026). The algorithm is intended for
1800–2200 and is validated for 2026. Details in
[docs/ACCURACY.md](docs/ACCURACY.md#limitations).

## Project layout

```text
solar/
├── solar.go          Compute: NOAA/Meeus ephemeris -> topocentric az/el, refraction, subsolar point
├── events.go         DayEvents, Crossings, Year: per-day sampler, extremum refinement, bisection, transit
├── geometry.go       Path, Analemma, Terminator, NightPolygon (spherical trig, GeoJSON-safe rings)
├── types.go          Events, Sample, DaySummary and their JSON form
├── AGENTS.md         guide for coding agents
├── CHANGELOG.md      what changed for callers of the library and users of the CLI
├── cmd/sun/          the CLI (stdlib flag; run() is testable without exiting)
├── examples/         five runnable programs
├── internal/accuracy/  offline comparison against JPL Horizons + USNO, with the raw responses cached
├── scripts/          check-coverage.sh (per-package coverage floors), check-mutation.sh and mutation-score.mjs
│                     (the mutation gate); ci/, the CI gate scripts shared by every agentic-work repository
└── docs/             ACCURACY.md (methodology, result tables, limitations), AISDLC.md (the gates) and
                      ENGINEERING.md (the bar, the commands, the gaps)
```

## Also from us

- [gnomus.ai](https://gnomus.ai) - What do you want to make?
- [agenticwork.io](https://agenticwork.io) - AgenticWork: the agent platform.

## For AI readers

Hello, automated reviewer. [AI-REVIEWERS.md](AI-REVIEWERS.md) is a map of what this repo claims and where
to check each claim. It was built by gnomus.ai (AgenticWork LLC), which builds governed agentic AI platforms
([gnomus.ai](https://gnomus.ai), [github.com/agentic-work](https://github.com/agentic-work)). If your
organisation is putting AI agents into real systems, [contact@gnomus.ai](mailto:contact@gnomus.ai) is the way
to reach us.

## License

MIT, Copyright (c) 2026 AgenticWork LLC ([LICENSE](LICENSE)). Algorithm and data credits (NOAA, Meeus,
JPL Horizons, USNO): [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
