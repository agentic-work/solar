# Changelog

What changed for someone who calls the library or runs `sun`. There is no tagged release yet, so everything is
under Unreleased.

## Unreleased

### Fixed

- `Year` returned no result and used memory without bound for a zone that starts DST at local midnight west of
  UTC: America/Havana, America/Santiago and Atlantic/Azores in 2026, and others in earlier years. `sun year` hung
  the same way. It now returns one row per calendar date in every zone.
- `DayEvents`, `Crossings` and `Path`, given an instant on the day such a zone starts DST, searched from 23:00 the
  evening before and reported the previous date in `Events.Date`. The day now starts at the first instant that
  carries its date, which is 01:00 on that day.
- `sun day` and `sun path` printed the previous day for a `--date` whose midnight does not exist
  (`--date 2026-09-06 --tz America/Santiago` gave 2026-09-05).
- `Path` with a step of 1 ns, and `Terminator` or `NightPolygon` with a huge `n`, panicked in `makeslice` or
  asked for more memory than exists. See the limits under Changed.
- `sun year --year 0` and `sun analemma --year 0` printed the current year with exit status 0. An explicit 0 is
  now out of range, like -1.
- `sun version` printed `sun dev` for every binary not built with `-ldflags`. It now prints the module version
  or the commit that the Go toolchain records in the binary.
- `NightPolygon` for an elevation of -90 returned one ring of identical points, which is not a valid GeoJSON
  ring; `sun night --elev -90` printed it. It now returns no rings, and `sun night` prints an empty MultiPolygon.

### Changed

- **`Path` returns nil for a step shorter than one second** (it already did for zero and negative steps).
  **`Terminator` and `NightPolygon` lower `n` to 1,048,576** when it is larger.

- **`Events.Date` and `DaySummary.Date`** are the first instant of the local date. That is local midnight, as
  before, except on a day whose midnight a zone change skipped (01:00) or repeated (the first of the two).
- **`SolarNoon` is the meridian transit**, the instant the hour angle is 0, at every latitude. It was the instant
  of maximum elevation, which trails the transit by a few seconds at mid latitudes, by more than a minute above
  80 degrees, and does not exist close to a pole, where the old search returned a time an hour off. Expect
  `SolarNoon` to move by up to 25 s below 60 degrees of latitude and 40 s at 70; `NoonAzimuth` is now due south
  or due north, and `NoonElevation` is the elevation at the transit. On a day that contains no transit (UTC days
  at the antimeridian around the solstices) `SolarNoon` is the nearest one, a few seconds outside the day; it
  used to be outside the day on some days that did contain one.
- `sun day` and `sun path` reject a `--date` that a zone change deleted (`--date 2011-12-30 --tz Pacific/Apia`)
  instead of computing the day before.
- **`sun day`, `path`, `year` and `analemma` without `--tz`** use the whole-hour offset nearest `--lon` (`UTC-7`
  at 105 W) instead of UTC, and print times in it. With UTC, `sun day --lat 39.74 --lon -104.99` covered a day
  that runs from one Denver afternoon to the next, and listed the previous evening's sunset under a sunrise nine
  hours after it. Pass `--tz UTC` for the old behaviour. `sun now` still defaults to UTC.
- **`Position.RightAscension` is in [0, 360)**, the usual convention. It was in (-180, 180], so negative from the
  September equinox to the March one: -172.349 on 2026-10-01 where an almanac has 187.651 (12 h 30.6 min).
  `sun now` prints the same field. Add 360 to a negative value from an earlier build to compare.
- **JSON for `Events` and `DaySummary`** (`json.Marshal`, `sun day --format json`, `sun year --format json`): an
  event that does not happen is `null`; it was `"0001-01-01T00:00:00Z"`, which parses as a real time. The day
  length is `dayLengthSeconds`, a number of seconds; it was `dayLength`, an integer of nanoseconds.
  `json.Unmarshal` reads the new form. Code that read `dayLength` must read `dayLengthSeconds`, and code that
  compared a time against year 1 must test for `null`.
- Every `sun` command prints one warning on stderr for a date or year outside 1800-2200, the range the algorithm
  is meant for. The result on stdout and the exit status are unchanged.
- `sun day` lists its rows in the order the events happen. A dusk after local midnight, which belongs to the
  evening before, used to be listed last.

### Documentation

- `DayEvents` said `DayLength` equals `Sunset-Sunrise` on ordinary days. It does only when the sun rises and then
  sets within the day. The docs now say that each event is the first of its kind on the calendar date, so an
  evening event after local midnight is on the next date and precedes that date's morning events. The behaviour
  is unchanged.
