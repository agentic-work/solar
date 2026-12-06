package solar

import (
	"fmt"
	"math"
	"sync"
	"testing"
	"time"
	_ "time/tzdata" // tests must not depend on the host zoneinfo database
)

// Reference sources (all queried 2026-10-04, values independent of this code):
//
//   USNO = U.S. Naval Observatory Astronomical Applications API,
//          https://aa.usno.navy.mil/api/rstt/oneday (rise/set/transit/civil
//          twilight, rounded to the minute).
//   SSO  = https://api.sunrise-sunset.org/json (nautical/astronomical twilight;
//          USNO's one-day API does not publish these). SSO's own rise/set run
//          ~1.5-2 min wider than USNO, so SSO-derived checks use a 3 min tolerance.

const (
	usnoTol = 2 * time.Minute
	ssoTol  = 3 * time.Minute
)

func mustLoc(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

// at builds a wall-clock time hh:mm on the given date in loc.
func at(loc *time.Location, y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, loc)
}

func near(t *testing.T, label string, got, want time.Time, tol time.Duration) {
	t.Helper()
	if got.IsZero() {
		t.Errorf("%s: got zero time, want %s", label, want.Format("2006-01-02 15:04 MST"))
		return
	}
	if d := got.Sub(want); d < -tol || d > tol {
		t.Errorf("%s: got %s, want %s ±%v (off by %v)", label,
			got.Format("2006-01-02 15:04:05 MST"), want.Format("2006-01-02 15:04 MST"), tol, d)
	}
	if got.Location() != want.Location() {
		t.Errorf("%s: location %v, want %v", label, got.Location(), want.Location())
	}
}

func TestDayEventsDenverSolstice(t *testing.T) {
	loc := mustLoc(t, "America/Denver")
	ev := DayEvents(at(loc, 2026, 6, 21, 15, 0), 39.7392, -104.9903)

	if want := at(loc, 2026, 6, 21, 0, 0); !ev.Date.Equal(want) {
		t.Errorf("Date = %v, want %v", ev.Date, want)
	}
	// USNO (tz=-7, dst=true): civil 05:00, rise 05:32, transit 13:02, set 20:31, civil end 21:04 MDT.
	near(t, "CivilDawn", ev.CivilDawn, at(loc, 2026, 6, 21, 5, 0), usnoTol)
	near(t, "Sunrise", ev.Sunrise, at(loc, 2026, 6, 21, 5, 32), usnoTol)
	near(t, "SolarNoon", ev.SolarNoon, at(loc, 2026, 6, 21, 13, 2), usnoTol)
	near(t, "Sunset", ev.Sunset, at(loc, 2026, 6, 21, 20, 31), usnoTol)
	near(t, "CivilDusk", ev.CivilDusk, at(loc, 2026, 6, 21, 21, 4), usnoTol)
	// SSO (UTC): nautical 10:18:09 / 03:45:33(+1d), astro 09:29:57 / 04:33:45(+1d) => MDT below.
	near(t, "NauticalDawn", ev.NauticalDawn, at(loc, 2026, 6, 21, 4, 18), ssoTol)
	near(t, "NauticalDusk", ev.NauticalDusk, at(loc, 2026, 6, 21, 21, 46), ssoTol)
	near(t, "AstroDawn", ev.AstroDawn, at(loc, 2026, 6, 21, 3, 30), ssoTol)
	near(t, "AstroDusk", ev.AstroDusk, at(loc, 2026, 6, 21, 22, 34), ssoTol)

	if ev.PolarDay || ev.PolarNight {
		t.Errorf("unexpected polar flags %+v", ev)
	}
	if got, want := ev.DayLength, 14*time.Hour+59*time.Minute; absDur(got-want) > usnoTol {
		t.Errorf("DayLength = %v, want ~%v (USNO set-rise)", got, want)
	}
	// Noon elevation: 90 - lat + decl(23.44) ≈ 73.70° (+ ~0.005° refraction); sun due south.
	if math.Abs(ev.NoonElevation-73.70) > 0.05 {
		t.Errorf("NoonElevation = %.3f, want ≈73.70", ev.NoonElevation)
	}
	if math.Abs(ev.NoonAzimuth-180) > 0.5 {
		t.Errorf("NoonAzimuth = %.3f, want ≈180", ev.NoonAzimuth)
	}
	// Golden hour: no published reference; check the defining property instead.
	for _, g := range []struct {
		name string
		t    time.Time
	}{{"GoldenAM", ev.GoldenAM}, {"GoldenPM", ev.GoldenPM}} {
		if g.t.IsZero() {
			t.Fatalf("%s is zero", g.name)
		}
		if e := Compute(g.t, 39.7392, -104.9903).GeometricElevation; math.Abs(e-6) > 0.01 {
			t.Errorf("%s elevation = %.4f, want 6", g.name, e)
		}
	}
	if !(ev.Sunrise.Before(ev.GoldenAM) && ev.GoldenAM.Before(ev.SolarNoon) &&
		ev.SolarNoon.Before(ev.GoldenPM) && ev.GoldenPM.Before(ev.Sunset)) {
		t.Errorf("events out of order: rise %v goldenAM %v noon %v goldenPM %v set %v",
			ev.Sunrise, ev.GoldenAM, ev.SolarNoon, ev.GoldenPM, ev.Sunset)
	}
}

func TestDayEventsCrossingPrecision(t *testing.T) {
	loc := mustLoc(t, "America/Denver")
	lat, lon := 39.7392, -104.9903
	ev := DayEvents(at(loc, 2026, 6, 21, 0, 0), lat, lon)
	for _, c := range []struct {
		name string
		t    time.Time
		h    float64
	}{
		{"Sunrise", ev.Sunrise, -0.833}, {"Sunset", ev.Sunset, -0.833},
		{"CivilDawn", ev.CivilDawn, -6}, {"CivilDusk", ev.CivilDusk, -6},
		{"NauticalDawn", ev.NauticalDawn, -12}, {"NauticalDusk", ev.NauticalDusk, -12},
		{"AstroDawn", ev.AstroDawn, -18}, {"AstroDusk", ev.AstroDusk, -18},
	} {
		// Sun moves ≤0.25°/min, so a <1 s root is within ~0.005° of the threshold.
		if e := Compute(c.t, lat, lon).GeometricElevation; math.Abs(e-c.h) > 0.005 {
			t.Errorf("%s elevation = %.5f, want %.3f", c.name, e, c.h)
		}
	}
	// SolarNoon is the maximum: ±1 min must not be higher.
	e0 := Compute(ev.SolarNoon, lat, lon).GeometricElevation
	for _, d := range []time.Duration{-time.Minute, time.Minute} {
		if e := Compute(ev.SolarNoon.Add(d), lat, lon).GeometricElevation; e > e0 {
			t.Errorf("elevation at noon%+v = %.6f > noon %.6f", d, e, e0)
		}
	}
}

func TestDayEventsGreenwichWinterSolstice(t *testing.T) {
	loc := mustLoc(t, "Europe/London")
	ev := DayEvents(at(loc, 2026, 12, 21, 9, 0), 51.4779, -0.0015)
	// USNO (tz=0): civil 07:23, rise 08:03, transit 11:58, set 15:53, civil end 16:33 GMT.
	near(t, "CivilDawn", ev.CivilDawn, at(loc, 2026, 12, 21, 7, 23), usnoTol)
	near(t, "Sunrise", ev.Sunrise, at(loc, 2026, 12, 21, 8, 3), usnoTol)
	near(t, "SolarNoon", ev.SolarNoon, at(loc, 2026, 12, 21, 11, 58), usnoTol)
	near(t, "Sunset", ev.Sunset, at(loc, 2026, 12, 21, 15, 53), usnoTol)
	near(t, "CivilDusk", ev.CivilDusk, at(loc, 2026, 12, 21, 16, 33), usnoTol)
	// SSO: nautical 06:39:42 / 17:16:26, astro 05:58:55 / 17:57:12 UTC.
	near(t, "NauticalDawn", ev.NauticalDawn, at(loc, 2026, 12, 21, 6, 40), ssoTol)
	near(t, "NauticalDusk", ev.NauticalDusk, at(loc, 2026, 12, 21, 17, 16), ssoTol)
	near(t, "AstroDawn", ev.AstroDawn, at(loc, 2026, 12, 21, 5, 59), ssoTol)
	near(t, "AstroDusk", ev.AstroDusk, at(loc, 2026, 12, 21, 17, 57), ssoTol)
	// Noon elevation ≈ 90 - 51.4779 - 23.44 = 15.08° geometric (+~0.06° refraction).
	if math.Abs(ev.NoonElevation-15.14) > 0.1 {
		t.Errorf("NoonElevation = %.3f, want ≈15.14", ev.NoonElevation)
	}
}

func TestDayEventsTromsoPolarNight(t *testing.T) {
	loc := mustLoc(t, "Europe/Oslo")
	ev := DayEvents(at(loc, 2026, 12, 21, 12, 0), 69.6492, 18.9553)
	// USNO (tz=1): "Object continuously below the Horizon"; civil 09:31 - 13:53 CET.
	if !ev.PolarNight || ev.PolarDay {
		t.Fatalf("PolarNight=%v PolarDay=%v, want night", ev.PolarNight, ev.PolarDay)
	}
	if !ev.Sunrise.IsZero() || !ev.Sunset.IsZero() || ev.DayLength != 0 {
		t.Errorf("polar night: sunrise %v sunset %v daylength %v, want zero", ev.Sunrise, ev.Sunset, ev.DayLength)
	}
	if !ev.GoldenAM.IsZero() || !ev.GoldenPM.IsZero() {
		t.Errorf("polar night: golden hour should not occur")
	}
	near(t, "CivilDawn", ev.CivilDawn, at(loc, 2026, 12, 21, 9, 31), usnoTol)
	near(t, "CivilDusk", ev.CivilDusk, at(loc, 2026, 12, 21, 13, 53), usnoTol)
	if ev.SolarNoon.IsZero() {
		t.Errorf("SolarNoon should still be reported during polar night")
	}
}

func TestDayEventsTromsoPolarDay(t *testing.T) {
	loc := mustLoc(t, "Europe/Oslo")
	ev := DayEvents(at(loc, 2026, 6, 21, 12, 0), 69.6492, 18.9553)
	// USNO (tz=2): "continuously above the Horizon" and "above the Twilight Limit"; upper transit 12:46.
	if !ev.PolarDay || ev.PolarNight {
		t.Fatalf("PolarDay=%v PolarNight=%v, want day", ev.PolarDay, ev.PolarNight)
	}
	if ev.DayLength != 24*time.Hour {
		t.Errorf("DayLength = %v, want 24h", ev.DayLength)
	}
	for name, v := range map[string]time.Time{
		"Sunrise": ev.Sunrise, "Sunset": ev.Sunset, "CivilDawn": ev.CivilDawn,
		"CivilDusk": ev.CivilDusk, "AstroDawn": ev.AstroDawn, "AstroDusk": ev.AstroDusk,
	} {
		if !v.IsZero() {
			t.Errorf("%s = %v, want zero during polar day", name, v)
		}
	}
	near(t, "SolarNoon", ev.SolarNoon, at(loc, 2026, 6, 21, 12, 46), usnoTol)
}

func TestDayEventsDSTNewYork(t *testing.T) {
	loc := mustLoc(t, "America/New_York")
	lat, lon := 40.7128, -74.0060

	// Spring forward 2026-03-08 (23 h day). USNO EDT: civil 06:52, rise 07:19,
	// transit 13:07, set 18:55, civil end 19:23.
	ev := DayEvents(at(loc, 2026, 3, 8, 20, 0), lat, lon)
	if want := at(loc, 2026, 3, 8, 0, 0); !ev.Date.Equal(want) {
		t.Errorf("Date = %v, want %v", ev.Date, want)
	}
	near(t, "spring CivilDawn", ev.CivilDawn, at(loc, 2026, 3, 8, 6, 52), usnoTol)
	near(t, "spring Sunrise", ev.Sunrise, at(loc, 2026, 3, 8, 7, 19), usnoTol)
	near(t, "spring SolarNoon", ev.SolarNoon, at(loc, 2026, 3, 8, 13, 7), usnoTol)
	near(t, "spring Sunset", ev.Sunset, at(loc, 2026, 3, 8, 18, 55), usnoTol)
	near(t, "spring CivilDusk", ev.CivilDusk, at(loc, 2026, 3, 8, 19, 23), usnoTol)
	if _, off := ev.Sunrise.Zone(); off != -4*3600 {
		t.Errorf("spring sunrise offset %d, want EDT", off)
	}

	// Fall back 2026-11-01 (25 h day). USNO EST: civil 05:58, rise 06:26,
	// transit 11:40, set 16:52, civil end 17:21.
	ev = DayEvents(at(loc, 2026, 11, 1, 1, 30), lat, lon)
	near(t, "fall CivilDawn", ev.CivilDawn, at(loc, 2026, 11, 1, 5, 58), usnoTol)
	near(t, "fall Sunrise", ev.Sunrise, at(loc, 2026, 11, 1, 6, 26), usnoTol)
	near(t, "fall SolarNoon", ev.SolarNoon, at(loc, 2026, 11, 1, 11, 40), usnoTol)
	near(t, "fall Sunset", ev.Sunset, at(loc, 2026, 11, 1, 16, 52), usnoTol)
	near(t, "fall CivilDusk", ev.CivilDusk, at(loc, 2026, 11, 1, 17, 21), usnoTol)
	if _, off := ev.Sunset.Zone(); off != -5*3600 {
		t.Errorf("fall sunset offset %d, want EST", off)
	}
}

func TestDayEventsEquatorEquinox(t *testing.T) {
	ev := DayEvents(time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC), 0, 0)
	// USNO (tz=0): rise 06:04, transit 12:07, set 18:11 => 12h07m.
	near(t, "Sunrise", ev.Sunrise, time.Date(2026, 3, 20, 6, 4, 0, 0, time.UTC), usnoTol)
	near(t, "SolarNoon", ev.SolarNoon, time.Date(2026, 3, 20, 12, 7, 0, 0, time.UTC), usnoTol)
	near(t, "Sunset", ev.Sunset, time.Date(2026, 3, 20, 18, 11, 0, 0, time.UTC), usnoTol)
	if want := 12*time.Hour + 7*time.Minute; absDur(ev.DayLength-want) > usnoTol {
		t.Errorf("DayLength = %v, want ~%v", ev.DayLength, want)
	}
}

func TestYearLength(t *testing.T) {
	loc := mustLoc(t, "America/Denver")
	for _, c := range []struct{ year, n int }{{2026, 365}, {2028, 366}} {
		rows := Year(c.year, 39.7392, -104.9903, loc)
		if len(rows) != c.n {
			t.Fatalf("Year(%d) = %d rows, want %d", c.year, len(rows), c.n)
		}
		if first := rows[0].Date; !first.Equal(time.Date(c.year, 1, 1, 0, 0, 0, 0, loc)) {
			t.Errorf("first row %v", first)
		}
		if last := rows[len(rows)-1].Date; !last.Equal(time.Date(c.year, 12, 31, 0, 0, 0, 0, loc)) {
			t.Errorf("last row %v", last)
		}
	}
}

func TestYearMatchesDayEvents(t *testing.T) {
	loc := mustLoc(t, "Europe/Oslo")
	lat, lon := 69.6492, 18.9553
	rows := Year(2026, lat, lon, loc)
	var polarDays, polarNights int
	for _, r := range rows {
		ev := DayEvents(r.Date, lat, lon)
		if !r.Sunrise.Equal(ev.Sunrise) || !r.Sunset.Equal(ev.Sunset) || !r.SolarNoon.Equal(ev.SolarNoon) ||
			r.DayLength != ev.DayLength || r.PolarDay != ev.PolarDay || r.PolarNight != ev.PolarNight ||
			r.NoonElevation != ev.NoonElevation {
			t.Fatalf("%s: Year row %+v != DayEvents %+v", r.Date.Format("2006-01-02"), r, ev)
		}
		if r.PolarDay {
			polarDays++
		}
		if r.PolarNight {
			polarNights++
		}
	}
	// Tromsø midnight sun ~May 18-Jul 26, polar night ~Nov 27-Jan 15: both several weeks.
	if polarDays < 50 || polarDays > 80 || polarNights < 35 || polarNights > 65 {
		t.Errorf("Tromsø polar days=%d nights=%d, implausible", polarDays, polarNights)
	}
}

// A sun that clears the horizon for less than one 10 min scan step must
// still produce a sunrise and sunset: the sampler refines the sampled maximum
// before looking for sign changes. The latitude is chosen so the noon
// geometric elevation peaks 0.002° above the sunrise threshold.
func TestDayEventsGrazingSunrise(t *testing.T) {
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	for _, lon := range []float64{0, 1.1, 2.3, 17, -63.4} {
		noon := DayEvents(day, 60, lon).SolarNoon
		lat := 90 + Compute(noon, 0, lon).Declination - sunriseElev - 0.002
		if peak := Compute(noon, lat, lon).GeometricElevation; peak < sunriseElev || peak > sunriseElev+0.003 {
			t.Fatalf("lon %v: setup peak %.5f not just above %v", lon, peak, sunriseElev)
		}
		ev := DayEvents(day, lat, lon)
		if ev.PolarNight || ev.Sunrise.IsZero() || ev.Sunset.IsZero() {
			t.Fatalf("lon %v lat %.4f: grazing sunrise missed: %+v", lon, lat, ev)
		}
		if ev.DayLength <= 0 || ev.DayLength >= scanStep {
			t.Errorf("lon %v: DayLength %v, want (0, %v)", lon, ev.DayLength, scanStep)
		}
		// Oracle: a 1 s scan around noon, affordable in a test.
		var first, last time.Time
		for o := -scanStep; o <= scanStep; o += time.Second {
			if Compute(noon.Add(o), lat, lon).GeometricElevation >= sunriseElev {
				if first.IsZero() {
					first = noon.Add(o)
				}
				last = noon.Add(o)
			}
		}
		near(t, "grazing Sunrise", ev.Sunrise, first, 2*time.Second)
		near(t, "grazing Sunset", ev.Sunset, last, 2*time.Second)
	}
}

// The mirror case at the other end of polar day: the sun dips below the
// sunrise threshold for a few minutes around its lower culmination, and that
// culmination falls inside the first or last scan step of the local day. The
// first and last samples have only one in-day neighbour, so this exercises the
// out-of-day neighbours daySampler.reset adds.
func TestDayEventsGrazingAtMidnight(t *testing.T) {
	day := time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)
	start, end := dayBounds(day)
	for _, c := range []struct {
		name  string
		lon   float64       // puts the lower culmination about 4 min inside the day
		lower time.Duration // approximate culmination offset from local midnight
	}{
		{"after midnight", -0.53, 4 * time.Minute},
		{"before next midnight", 1.47, 24*time.Hour - 4*time.Minute},
	} {
		// Oracle: 1 s scans around the culmination, affordable in a test.
		culm := start.Add(c.lower)
		low, lowEl := culm, math.Inf(1)
		for o := -5 * time.Minute; o <= 5*time.Minute; o += time.Second {
			if e := Compute(culm.Add(o), 66, c.lon).GeometricElevation; e < lowEl {
				low, lowEl = culm.Add(o), e
			}
		}
		lat := 90 - Compute(low, 0, c.lon).Declination + sunriseElev - 0.002
		var below []time.Time
		for o := -5 * time.Minute; o <= 5*time.Minute; o += time.Second {
			if Compute(low.Add(o), lat, c.lon).GeometricElevation < sunriseElev {
				below = append(below, low.Add(o))
			}
		}
		if len(below) == 0 || !below[0].After(start) || !below[len(below)-1].Before(end) {
			t.Fatalf("%s: setup dip %v not inside the day", c.name, below)
		}
		segStart := start.Add(c.lower.Truncate(scanStep))
		for _, o := range []time.Time{segStart, segStart.Add(scanStep)} {
			if Compute(o, lat, c.lon).GeometricElevation < sunriseElev {
				t.Fatalf("%s: setup sample at %v is already below the threshold", c.name, o)
			}
		}

		ev := DayEvents(day, lat, c.lon)
		if ev.PolarDay || ev.Sunrise.IsZero() || ev.Sunset.IsZero() {
			t.Fatalf("%s lat %.4f: dip missed: %+v", c.name, lat, ev)
		}
		near(t, c.name+" Sunset", ev.Sunset, below[0], 2*time.Second)
		near(t, c.name+" Sunrise", ev.Sunrise, below[len(below)-1], 2*time.Second)
		if want := end.Sub(start) - below[len(below)-1].Sub(below[0]); absDur(ev.DayLength-want) > 3*time.Second {
			t.Errorf("%s: DayLength %v, want %v", c.name, ev.DayLength, want)
		}
	}
}

// Pacific/Apia skipped 2011-12-30. 12-29 is still a full 24 h day ending at
// 12-31 00:00 +14, and Year must neither duplicate nor invent a day.
func TestDeletedCalendarDay(t *testing.T) {
	apia := mustLoc(t, "Pacific/Apia")
	lat, lon := -13.83, -171.76
	ev := DayEvents(time.Date(2011, 12, 29, 12, 0, 0, 0, apia), lat, lon)
	if ev.Sunrise.IsZero() || ev.Sunset.IsZero() || ev.PolarDay || ev.PolarNight {
		t.Fatalf("Apia 2011-12-29: %+v", ev)
	}
	if got := ev.Sunrise.Format("2006-01-02"); got != "2011-12-29" {
		t.Errorf("sunrise on %s, want 2011-12-29", got)
	}
	if n := len(Path(ev.Date, lat, lon, time.Hour)); n != 25 {
		t.Errorf("Path over 2011-12-29: %d hourly samples, want 25", n)
	}
	rows := Year(2011, lat, lon, apia)
	if len(rows) != 364 {
		t.Fatalf("Year(2011, Apia) = %d rows, want 364", len(rows))
	}
	for i := 1; i < len(rows); i++ {
		prev, cur := rows[i-1].Date, rows[i].Date
		if !cur.After(prev) || cur.Sub(prev) > 24*time.Hour+time.Hour {
			t.Fatalf("rows %d-%d: %v then %v", i-1, i, prev, cur)
		}
		if prev.Format("01-02") == "12-29" && cur.Format("01-02") != "12-31" {
			t.Errorf("after 12-29 comes %v, want 12-31", cur)
		}
	}
}

func TestCrossingsMatchesDayEvents(t *testing.T) {
	loc := mustLoc(t, "Australia/Sydney")
	day := time.Date(2026, 3, 20, 0, 0, 0, 0, loc)
	lat, lon := -33.8688, 151.2093
	ev := DayEvents(day, lat, lon)
	for _, c := range []struct {
		h        float64
		up, down time.Time
	}{
		{civilElev, ev.CivilDawn, ev.CivilDusk},
		{sunriseElev, ev.Sunrise, ev.Sunset},
		{goldenElev, ev.GoldenAM, ev.GoldenPM},
	} {
		up, down := Crossings(day, lat, lon, c.h)
		if !up.Equal(c.up) || !down.Equal(c.down) {
			t.Errorf("Crossings(%v) = %v, %v; DayEvents %v, %v", c.h, up, down, c.up, c.down)
		}
	}
	// Above the noon elevation (~56°) there is no crossing at all.
	if up, down := Crossings(day, lat, lon, 80); !up.IsZero() || !down.IsZero() {
		t.Errorf("Crossings above the noon sun: %v, %v", up, down)
	}
}

// DayEvents keeps its sampler buffer on the stack.
func TestDayEventsDoesNotAllocate(t *testing.T) {
	loc := mustLoc(t, "America/Denver")
	day := time.Date(2026, 6, 21, 0, 0, 0, 0, loc)
	if n := testing.AllocsPerRun(20, func() { DayEvents(day, 39.74, -104.99) }); n != 0 {
		t.Errorf("DayEvents allocates %v times per call, want 0", n)
	}
}

// The package keeps no mutable state; run under -race (as CI does) this
// shows concurrent callers do not interfere.
func TestConcurrentUse(t *testing.T) {
	loc := mustLoc(t, "Europe/Oslo")
	day := time.Date(2026, 3, 20, 0, 0, 0, 0, loc)
	want := DayEvents(day, 69.6492, 18.9553)
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := DayEvents(day, 69.6492, 18.9553); got != want {
				errs <- fmt.Sprintf("%+v", got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("concurrent DayEvents differs: %s", e)
	}
}

func BenchmarkDayEvents(b *testing.B) {
	loc := mustLoc(b, "America/Denver")
	day := time.Date(2026, 6, 21, 0, 0, 0, 0, loc)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		DayEvents(day, 39.74, -104.99)
	}
}

func BenchmarkYear(b *testing.B) {
	loc := mustLoc(b, "America/Denver")
	for i := 0; i < b.N; i++ {
		Year(2026, 39.7392, -104.9903, loc)
	}
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// America/Sitka switched from Russian to American local mean time on
// 1867-10-18, which made the local day containing 1867-10-19 noon about 48 h
// long. That needs more knots than knotBuf; the sampler used to index past
// its fixed array and panic. The result must still be a coherent day:
// events inside it, and DayLength equal to a brute-force count of the time
// the sun spends above the sunrise threshold.
func TestDayEventsLongLocalDay(t *testing.T) {
	sitka := mustLoc(t, "America/Sitka")
	lat, lon := 57.05, -135.33
	day := time.Date(1867, 10, 19, 12, 0, 0, 0, sitka)
	start, end := dayBounds(day)
	if span := end.Sub(start); span <= 26*time.Hour {
		t.Fatalf("Sitka 1867-10-19 spans %v; the regression needs a day longer than 26h", span)
	}
	ev := DayEvents(day, lat, lon)
	for _, e := range []struct {
		name string
		at   time.Time
	}{{"Sunrise", ev.Sunrise}, {"Sunset", ev.Sunset}, {"SolarNoon", ev.SolarNoon}} {
		if e.at.Before(start) || !e.at.Before(end) {
			t.Errorf("%s %v outside the local day [%v, %v)", e.name, e.at, start, end)
		}
	}
	if ev.PolarDay || ev.PolarNight {
		t.Errorf("Sitka in October is neither polar day nor night: %+v", ev)
	}
	var above time.Duration
	for o := time.Duration(0); o < end.Sub(start); o += time.Minute {
		if Compute(start.Add(o), lat, lon).GeometricElevation >= sunriseElev {
			above += time.Minute
		}
	}
	if d := absDur(ev.DayLength - above); d > 3*time.Minute {
		t.Errorf("DayLength %v, brute force %v (off by %v)", ev.DayLength, above, d)
	}
	var row *DaySummary
	rows := Year(1867, lat, lon, sitka)
	for i := range rows {
		if rows[i].Date.Equal(ev.Date) {
			row = &rows[i]
		}
	}
	if row == nil {
		t.Fatalf("Year(1867, Sitka) has no row for %v", ev.Date)
	}
	if !row.Sunrise.Equal(ev.Sunrise) || !row.Sunset.Equal(ev.Sunset) || row.DayLength != ev.DayLength {
		t.Errorf("Year row %+v differs from DayEvents %+v", *row, ev)
	}
}

// fuzzZones mixes ordinary zones with ones whose history has unusual local
// days: Sitka's ~48 h day (1867), Apia's deleted day (2011), Kiritimati's
// skipped day (1994), Lord Howe's 30 min DST and Troll's 2 h DST.
var fuzzZones = []string{
	"UTC", "America/Sitka", "America/Juneau", "Pacific/Apia", "Pacific/Kiritimati",
	"Australia/Lord_Howe", "Europe/Oslo", "America/Denver", "Asia/Kathmandu", "Antarctica/Troll",
}

// FuzzDayEvents checks that DayEvents never panics and returns a coherent
// day for any instant, place and zone: every event lies in the local day,
// DayLength fits in it, and the polar flags agree with the sunrise/sunset.
func FuzzDayEvents(f *testing.F) {
	f.Add(time.Date(1867, 10, 19, 12, 0, 0, 0, time.UTC).Unix(), 57.05, -135.33, uint8(1))
	f.Add(time.Date(2011, 12, 29, 12, 0, 0, 0, time.UTC).Unix(), -13.83, -171.76, uint8(3))
	f.Add(time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC).Unix(), 69.6492, 18.9553, uint8(6))
	f.Add(time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC).Unix(), 39.74, -104.99, uint8(7))
	locs := make([]*time.Location, len(fuzzZones))
	for i, name := range fuzzZones {
		locs[i] = mustLoc(f, name)
	}
	f.Fuzz(func(t *testing.T, unix int64, lat, lon float64, zone uint8) {
		if math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) {
			t.Skip()
		}
		// Years 1800-2200 cover every zone transition in tzdata.
		const lo, hi = -5364662400, 7258118400
		unix = lo + ((unix%(hi-lo))+(hi-lo))%(hi-lo)
		lat = math.Max(-90, math.Min(90, lat))
		lon = math.Mod(lon, 360)
		day := time.Unix(unix, 0).In(locs[int(zone)%len(locs)])
		start, end := dayBounds(day)
		ev := DayEvents(day, lat, lon)
		for _, e := range []struct {
			name string
			at   time.Time
		}{
			{"Sunrise", ev.Sunrise}, {"Sunset", ev.Sunset},
			{"CivilDawn", ev.CivilDawn}, {"CivilDusk", ev.CivilDusk},
			{"NauticalDawn", ev.NauticalDawn}, {"NauticalDusk", ev.NauticalDusk},
			{"AstroDawn", ev.AstroDawn}, {"AstroDusk", ev.AstroDusk},
			{"GoldenAM", ev.GoldenAM}, {"GoldenPM", ev.GoldenPM},
		} {
			if !e.at.IsZero() && (e.at.Before(start) || e.at.After(end)) {
				t.Errorf("%s %v outside the local day [%v, %v]", e.name, e.at, start, end)
			}
		}
		if ev.DayLength < 0 || ev.DayLength > end.Sub(start) {
			t.Errorf("DayLength %v outside [0, %v]", ev.DayLength, end.Sub(start))
		}
		crossed := !ev.Sunrise.IsZero() || !ev.Sunset.IsZero()
		polar := ev.PolarDay || ev.PolarNight
		if ev.PolarDay && ev.PolarNight || crossed && polar || !crossed && !polar {
			t.Errorf("inconsistent flags: rise %v set %v polarDay %v polarNight %v",
				ev.Sunrise, ev.Sunset, ev.PolarDay, ev.PolarNight)
		}
	})
}

// A nil location means UTC.
func TestYearNilLocationIsUTC(t *testing.T) {
	got, want := Year(2026, 51.4779, -0.0015, nil), Year(2026, 51.4779, -0.0015, time.UTC)
	if len(got) != len(want) {
		t.Fatalf("Year(nil) has %d rows, Year(UTC) %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("row %d: Year(nil) %+v, Year(UTC) %+v", i, got[i], want[i])
		}
	}
}

// The knot buffer holds any local day up to 26 h, so DST days (23 h and 25 h)
// stay allocation-free too; only a longer day, which tzdata has only in
// historic local-mean-time changes, moves the knots to the heap.
func TestDayEventsAllocatesOnlyPast26Hours(t *testing.T) {
	cases := []struct {
		zone     string
		y        int
		m        time.Month
		d        int
		lat, lon float64
		allocs   bool
	}{
		{"America/New_York", 2026, 3, 8, 40.71, -74.01, false},  // 23 h
		{"America/New_York", 2026, 11, 1, 40.71, -74.01, false}, // 25 h
		{"America/Sitka", 1867, 10, 19, 57.05, -135.33, true},   // about 48 h
	}
	for _, c := range cases {
		day := time.Date(c.y, c.m, c.d, 12, 0, 0, 0, mustLoc(t, c.zone))
		start, end := dayBounds(day)
		n := testing.AllocsPerRun(5, func() { DayEvents(day, c.lat, c.lon) })
		if (n > 0) != c.allocs {
			t.Errorf("%s %s (%v long): %v allocations per call, want allocations = %v",
				c.zone, start.Format("2006-01-02"), end.Sub(start), n, c.allocs)
		}
	}
}
