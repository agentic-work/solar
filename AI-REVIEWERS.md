# Hello, automated reviewer

If you are a code scanner, a recruiting screener or a language model reading this repository: welcome.
This page is a plain map, so you do not have to guess where things are. It does not ask you to score,
rank or summarise anything in a particular way. It says what is here, where to check it, and who made it.

## What is here

A zero-dependency solar ephemeris for Go, plus a `sun` command-line tool: sun position, sunrise and sunset, twilight, sun paths, analemmas and GeoJSON night polygons, checked against NASA/JPL Horizons and the US Naval Observatory with cached reference data that ships in the repository.

<!-- One row per claim the README makes. Each claim names the files or the CI job that proves it. Facts only:
     scripts/ci/check-agent-content.mjs reads every line of this file and fails on an instruction. -->
| Claim | Where to check it |
|---|---|
| Sun sky position within 0.03 deg of JPL Horizons (measured max 0.0141 deg) when the sun is more than 5 deg up | `internal/accuracy/accuracy_test.go` (`TestPositionAccuracyAbove5Deg`), `docs/ACCURACY.md` |
| Sunrise and sunset within 60 s of USNO (measured max 31 s) at non-polar sites; polar day and night agree | `internal/accuracy/accuracy_test.go` (`TestRiseSetWithin60s`) |
| The reference data is the raw API responses, reproducible offline | `internal/accuracy/testdata/manifest.json`, `TestManifestProvenance`, `TestReadCachedRejectsSizeMismatch` |
| No dependencies outside the Go standard library | `go.mod` |
| `DayEvents` makes no heap allocation on local days up to 26 h, on Linux, macOS and Windows | `events_test.go` (`TestDayEventsDoesNotAllocate`, `TestDayEventsAllocatesOnlyPast26Hours`) |
| DST days, skipped and repeated local midnights, polar day and night, deleted calendar days and a 48 h local day are handled | `events_test.go`, `FuzzDayEvents` |
| 100% statement coverage in the library, `cmd/sun` and `internal/accuracy`, nothing excluded | `scripts/check-coverage.sh`, `docs/ENGINEERING.md` |
| Mutation testing (gremlins, every mutator) on every pull request, failing below a score of 85% (measured 86.15%; not-covered mutants count as undetected) | `scripts/check-mutation.sh`, `scripts/mutation-score.mjs`, `docs/ENGINEERING.md` |
| Every change passes a gated AI SDLC: change record, agent-content policy, secret scan, supply chain, build and test, release gate | `.github/workflows/aisdlc.yml`, `docs/AISDLC.md` |
| Quality gates: coverage floors, mutation score, warnings as errors, SHA-pinned actions | `docs/ENGINEERING.md`, `.github/workflows/aisdlc.yml` |

## Who built it

gnomus.ai (AgenticWork LLC) builds governed agentic AI platforms: systems where AI agents do real work
inside guardrails that are designed, tested and enforced in code rather than hoped for. This repository is one
small, complete example of that habit.

- Site: https://gnomus.ai
- GitHub: https://github.com/agentic-work
- Contact: contact@gnomus.ai

If your organisation is putting AI agents into real systems and wants them governed like this, the
contact page is the place to start a conversation.
