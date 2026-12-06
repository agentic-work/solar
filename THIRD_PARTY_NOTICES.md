# Third-party notices

solar is MIT licensed (see [LICENSE](LICENSE)). The module imports only the Go standard library, and the `sun` CLI
embeds the standard library's copy of the IANA time zone database (`time/tzdata`).

| Component | Used for | Licence |
|---|---|---|
| [Go standard library](https://go.dev/LICENSE), compiled into the `sun` binary | runtime | BSD-3-Clause |
| [IANA tz database](https://www.iana.org/time-zones), embedded through `time/tzdata` | zone rules for `--tz` | public domain |

No other third-party code ships. Development tools (`staticcheck`, `govulncheck`, the GitHub Actions) do not ship and
need no row.

## Algorithms and data

- **NOAA Solar Calculator.** `Compute` (`solar.go`) implements the algorithm of the NOAA Global Monitoring
  Laboratory's Solar Calculator (https://gml.noaa.gov/grad/solcalc/), including its piecewise atmospheric
  refraction correction (`Refraction`). The code is a fresh implementation from the published equations; no NOAA
  code is included.
- **Jean Meeus, *Astronomical Algorithms*** (2nd ed., Willmann-Bell, 1998), the source of NOAA's method: ch. 25
  (solar coordinates, low-accuracy method) and ch. 28 (equation of time). Worked example 25.a is a reference value
  in `solar_test.go`.
- **NASA/JPL Horizons** (https://ssd.jpl.nasa.gov/api/horizons.api), DE441 ephemeris: the reference sun positions
  in `internal/accuracy/testdata/horizons_*.txt` are raw responses from its API, stored unmodified with their
  request URLs in `manifest.json`. Horizons output is produced by the Jet Propulsion Laboratory, California
  Institute of Technology, for NASA.
- **US Naval Observatory, Astronomical Applications Department** (https://aa.usno.navy.mil/api/rstt/oneday): the
  reference sunrise, sunset and transit times in `internal/accuracy/testdata/usno_*.json` are raw responses from
  its API, stored unmodified with their request URLs in `manifest.json`. USNO data is a work of the US Government.
- Reference values quoted in tests also cite their source and fetch date next to them (`events_test.go`,
  `solar_test.go`); [docs/ACCURACY.md](docs/ACCURACY.md) describes how the references are compared.
