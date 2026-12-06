package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// makeCache writes files and a manifest.json that records each one's size, as
// a fetch would, and returns the directory.
func makeCache(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	var man []ManifestEntry
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		man = append(man, ManifestEntry{File: name, Source: "test", URL: "https://example.org/" + name,
			FetchedUTC: "2026-10-04T00:00:00Z", Bytes: len(content)})
	}
	sort.Slice(man, func(i, j int) bool { return man[i].File < man[j].File })
	b, err := json.Marshal(man)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// horizonsTable is a minimal Horizons observer table with one row per
// elevation, at successive hours of 2026-06-21 UTC.
func horizonsTable(refracted bool, els ...string) string {
	atmos := "NO (AIRLESS)"
	if refracted {
		atmos = "YES (earth)"
	}
	var b strings.Builder
	b.WriteString("Center geodetic : 255.01, 39.74, 1.6 {E-lon(deg),Lat(deg),Alt(km)}\n")
	b.WriteString("Atmos refraction: " + atmos + "\n$$SOE\n")
	for i, el := range els {
		b.WriteString(" 2026-Jun-21 " + []string{"18", "19", "20"}[i] + ":00:00.000, ,m, 90.1, 23.4, 180.0, " +
			el + ",\n")
	}
	b.WriteString("$$EOE\n")
	return b.String()
}

// usnoDay is a minimal USNO rstt/oneday response at tz -7.
func usnoDay(sundata string) string {
	return `{"properties": {"data": {"tz": -7.0, "sundata": [` + sundata + `]}}}`
}

const denverJune = `{"phen": "Rise", "time": "05:31"}, {"phen": "Set", "time": "20:31"},
	{"phen": "Upper Transit", "time": "13:01"}`

func TestLoadManifestErrors(t *testing.T) {
	if _, err := loadManifest(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing manifest: err = %v, want fs.ErrNotExist", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(dir); err == nil || !strings.HasPrefix(err.Error(), "manifest.json: ") {
		t.Errorf("truncated manifest: err = %v, want a manifest.json error", err)
	}
}

func TestReadCachedMissingFile(t *testing.T) {
	if _, err := readCached(t.TempDir(), ManifestEntry{File: "gone.txt"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestParseHorizonsErrorsNameTheProblem(t *testing.T) {
	const head = "Atmos refraction: NO\nCenter geodetic : 255.01, 39.74, 1.6 {x}\n"
	cases := []struct {
		name, body, want string
		wantErr          error
	}{
		{"one site field", "Center geodetic : 255.01 {x}\n", "one site field: bad site line", nil},
		{"bad time", head + "$$SOE\n 2026-Foo-01 00:00:00.000, , , 1, 2, 3, 4,\n$$EOE\n",
			"bad time: parsing time", nil},
		{"line too long", head + strings.Repeat("x", 1<<20) + "\n", "", bufio.ErrTooLong},
	}
	for _, c := range cases {
		_, err := parseHorizons(c.name, strings.NewReader(c.body))
		if err == nil {
			t.Errorf("%s: parsed without error", c.name)
			continue
		}
		if c.want != "" && !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: err = %q, want it to start %q", c.name, err, c.want)
		}
		if c.wantErr != nil && !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
		}
	}
	// Two fields, longitude and latitude, are enough: the altitude is unused.
	hf, err := parseHorizons("two fields", strings.NewReader("Atmos refraction: NO\n"+
		"Center geodetic : 10.5, -20.25 {x}\n$$SOE\n 2026-Jan-01 00:00:00.000, , , 1, 2, 3, 4,\n$$EOE\n"))
	if err != nil || hf.Lon != 10.5 || hf.Lat != -20.25 {
		t.Errorf("two site fields: %+v, %v", hf, err)
	}
}

func TestLoadHorizonsErrors(t *testing.T) {
	cases := []struct {
		name    string
		dir     string
		want    string
		wantErr error
	}{
		{"missing file", missingFile(t, "horizons_denver_weekly_airless.txt"), "", fs.ErrNotExist},
		{"garbage", makeCache(t, map[string]string{"horizons_denver_weekly_airless.txt": "garbage\n"}),
			"horizons_denver_weekly_airless.txt: not a Horizons observer table", nil},
		{"unknown site",
			makeCache(t, map[string]string{"horizons_mars_weekly_airless.txt": horizonsTable(false, "10")}),
			"horizons_mars_weekly_airless.txt: unknown site \"mars\"", nil},
	}
	for _, c := range cases {
		m, err := loadManifest(c.dir)
		if err != nil {
			t.Fatal(err)
		}
		hfs, err := loadHorizons(c.dir, m)
		if err == nil {
			t.Errorf("%s: loaded %d files without error", c.name, len(hfs))
			continue
		}
		if c.want != "" && !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: err = %q, want it to start %q", c.name, err, c.want)
		}
		if c.wantErr != nil && !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
		}
	}
}

// missingFile is a cache whose manifest lists name, which is then deleted.
func missingFile(t *testing.T, name string) string {
	t.Helper()
	dir := makeCache(t, map[string]string{name: "x"})
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestParseUSNORejectsBadTime(t *testing.T) {
	if _, err := parseUSNO([]byte(usnoDay(`{"phen": "Rise", "time": "5h31"}`)), "2026-06-21"); err == nil {
		t.Error("a rise time of 5h31 was accepted")
	}
}

func TestLoadRiseSetErrors(t *testing.T) {
	cases := []struct {
		name    string
		dir     string
		want    string
		wantErr error
	}{
		{"unknown site", makeCache(t, map[string]string{"usno_mars_2026-06-21.json": usnoDay(denverJune)}),
			"usno_mars_2026-06-21.json: unknown site \"mars\"", nil},
		{"missing file", missingFile(t, "usno_denver_2026-06-21.json"), "", fs.ErrNotExist},
		{"USNO error", makeCache(t, map[string]string{"usno_denver_2026-06-21.json": `{"error": "Invalid date"}`}),
			"usno_denver_2026-06-21.json: Invalid date", nil},
		{"bad date", makeCache(t, map[string]string{"usno_denver_2026-13-01.json": usnoDay("")}),
			"usno_denver_2026-13-01.json: parsing time", nil},
	}
	for _, c := range cases {
		m, err := loadManifest(c.dir)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := loadRiseSet(c.dir, m)
		if err == nil {
			t.Errorf("%s: loaded %d site-days without error", c.name, len(rs))
			continue
		}
		if c.want != "" && !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: err = %q, want it to start %q", c.name, err, c.want)
		}
		if c.wantErr != nil && !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
		}
	}
}

// Disagreement on polar day or night, or on whether a sunrise or sunset
// happens, is a mismatch. A transit USNO omits is not, and is left out of the
// transit statistics; polar sites are left out of the rise/set statistics.
func TestRiseSetStatsMismatches(t *testing.T) {
	denver, _ := siteByKey("denver")
	tromso, _ := siteByKey("tromso")
	at := func(h, m int) time.Time { return time.Date(2026, 6, 21, h, m, 0, 0, time.UTC) }
	rs := []RiseSet{
		{Site: denver, Date: "2026-06-21", USNOPolarDay: true,
			USNORise: at(12, 0), GoRise: at(12, 0), GoSet: at(3, 0), GoTransit: at(19, 0)},
		{Site: tromso, Date: "2026-03-20", USNORise: at(5, 0), GoRise: at(5, 1),
			USNOTransit: at(11, 0), GoTransit: at(11, 0)},
	}
	riseSet, transit, mm := RiseSetStats(rs)
	want := []string{
		"Denver 2026-06-21: polar day/night solar=false/false USNO=true/false",
		"Denver 2026-06-21 set: solar present=true, USNO present=false",
	}
	if strings.Join(mm, "\n") != strings.Join(want, "\n") {
		t.Errorf("mismatches = %q, want %q", mm, want)
	}
	if riseSet.N != 1 || riseSet.MaxAbs != 0 {
		t.Errorf("rise/set stats %+v, want only Denver's rise, 0 s", riseSet)
	}
	if transit.N != 1 || transit.MaxAbs != 0 {
		t.Errorf("transit stats %+v, want only Tromsø's, 0 s", transit)
	}
}

func TestReportErrors(t *testing.T) {
	empty := t.TempDir()
	cases := []struct {
		name, dir, want string
	}{
		{"no cache", empty, "no cache in " + empty + " (run with --fetch): "},
		{"bad Horizons file", makeCache(t, map[string]string{"horizons_denver_weekly_airless.txt": "garbage\n"}),
			"horizons_denver_weekly_airless.txt: not a Horizons observer table"},
		{"bad USNO file", makeCache(t, map[string]string{"usno_denver_2026-06-21.json": "{"}),
			"usno_denver_2026-06-21.json: "},
	}
	for _, c := range cases {
		var b strings.Builder
		err := report(&b, c.dir)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to start %q", c.name, err, c.want)
		}
		if b.Len() != 0 {
			t.Errorf("%s: wrote %d bytes before failing", c.name, b.Len())
		}
	}
}

// The report has a row for each quantity and band with samples, and none for
// the rest; event presence mismatches are listed instead of the all-agree line.
func TestReportListsOnlyWhatWasMeasured(t *testing.T) {
	dir := makeCache(t, map[string]string{
		"horizons_denver_hourly_refracted.txt": horizonsTable(true, "60", "30"),
		"usno_denver_2026-06-21.json": usnoDay(`{"phen": "Object continuously above the Horizon", "time": null}, ` +
			denverJune),
	})
	var b strings.Builder
	if err := report(&b, dir); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"| " + QElRefr + " | el > 5° | 2 |",
		"Event presence mismatches:\n\n- Denver 2026-06-21: polar day/night solar=false/false USNO=true/false\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	for _, absent := range []string{QElGeo, QAz, "0° ≤ el ≤ 5°", "el < 0°", "agrees with USNO"} {
		if strings.Contains(out, absent) {
			t.Errorf("report has %q, which nothing measured:\n%s", absent, out)
		}
	}
}

// docs/ACCURACY.md publishes the harness's result tables ("Pasted from go run
// ./internal/accuracy"), and the README quotes them. The tables the report
// prints from the cache must be exactly the published ones, row for row.
func TestReportTablesArePublished(t *testing.T) {
	var b strings.Builder
	if err := report(&b, testDir); err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "ACCURACY.md"))
	if err != nil {
		t.Fatal(err)
	}
	results := string(doc)
	start, end := strings.Index(results, "\n## Results\n"), strings.Index(results, "\n## Limitations\n")
	if start < 0 || end < start {
		t.Fatal("docs/ACCURACY.md has no Results section before Limitations")
	}
	got, want := tableRows(b.String()), tableRows(results[start:end])
	if len(want) == 0 {
		t.Fatal("no table rows in the Results section of docs/ACCURACY.md")
	}
	for i := 0; i < max(len(got), len(want)); i++ {
		g, w := "(none)", "(none)"
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Errorf("table row %d:\nreport: %s\ndocs:   %s", i, g, w)
		}
	}
}

func tableRows(s string) []string {
	var rows []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "|") {
			rows = append(rows, l)
		}
	}
	return rows
}

// Stat keeps the count, mean, RMS and the largest absolute error with where
// it happened; the first sample is the worst so far even when it is 0.
func TestStatAccumulates(t *testing.T) {
	var s Stat
	for _, x := range []struct {
		e     float64
		where string
	}{{0, "first"}, {-3, "second"}, {2, "third"}, {3, "fourth"}} {
		s.Add(x.e, x.where)
	}
	if s.N != 4 || s.MaxAbs != 3 || s.WorstAt != "second" {
		t.Errorf("N, MaxAbs, WorstAt = %d, %v, %q; want 4, 3, \"second\"", s.N, s.MaxAbs, s.WorstAt)
	}
	if s.Mean() != 0.5 || s.RMS() != math.Sqrt(22.0/4) {
		t.Errorf("Mean, RMS = %v, %v; want 0.5, %v", s.Mean(), s.RMS(), math.Sqrt(22.0/4))
	}
	var one Stat
	one.Add(0, "only")
	if one.WorstAt != "only" {
		t.Errorf("WorstAt after one 0 sample = %q, want \"only\"", one.WorstAt)
	}
	var empty Stat
	if empty.Mean() != 0 || empty.RMS() != 0 {
		t.Errorf("empty Stat: Mean, RMS = %v, %v; want 0, 0", empty.Mean(), empty.RMS())
	}
}

// The report states how many files and Horizons rows it compared and the
// earliest and latest fetch times, whatever order the manifest lists them in.
func TestReportStatesCacheExtent(t *testing.T) {
	dir := makeCache(t, map[string]string{
		"horizons_denver_hourly_airless.txt":   horizonsTable(false, "60", "30", "-3"),
		"horizons_denver_hourly_refracted.txt": horizonsTable(true, "60"),
	})
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	m[0].FetchedUTC, m[1].FetchedUTC = "2026-10-05T02:10:01Z", "2026-10-05T02:07:43Z"
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := report(&out, dir); err != nil {
		t.Fatal(err)
	}
	want := "Reference cache: 2 files, fetched 2026-10-05T02:07:43Z .. 2026-10-05T02:10:01Z. Horizons rows: 4."
	if !strings.Contains(out.String(), want) {
		t.Errorf("report lacks %q:\n%s", want, out.String())
	}
}

// bandOf puts each elevation in the band its label names: "el > 5°",
// "0° ≤ el ≤ 5°", "el < 0°", boundaries included as written.
func TestBandOfMatchesLabels(t *testing.T) {
	for _, c := range []struct {
		el   float64
		want int
	}{{90, 0}, {5.000001, 0}, {5, 1}, {0, 1}, {-0.000001, 2}, {-90, 2}} {
		if got := bandOf(c.el); got != c.want {
			t.Errorf("bandOf(%v) = %d (%s), want %d (%s)", c.el, got, bands[got], c.want, bands[c.want])
		}
	}
}

// A table is refused unless it has the refraction line, the site line and at
// least one row; one bad coordinate spoils the site line; a row needs the
// seven columns read, and a trailing comma is optional.
func TestParseHorizonsNeedsEveryPart(t *testing.T) {
	const atmos, site = "Atmos refraction: NO\n", "Center geodetic : 255.01, 39.74, 1.6 {x}\n"
	const rows = "$$SOE\n 2026-Jan-01 00:00:00.000, , , 1, 2, 3, 4,\n$$EOE\n"
	for name, body := range map[string]string{
		"no refraction line": site + rows,
		"no site line":       atmos + rows,
		"no rows":            atmos + site + "$$SOE\n$$EOE\n",
		"bad latitude":       atmos + "Center geodetic : 255.01, north {x}\n" + rows,
		"bad longitude":      atmos + "Center geodetic : east, 39.74 {x}\n" + rows,
	} {
		if _, err := parseHorizons(name, strings.NewReader(body)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
	hf, err := parseHorizons("seven columns", strings.NewReader(atmos+site+
		"$$SOE\n 2026-Jan-01 00:00:00.000, , , 1, 2, 3, 4\n$$EOE\n"))
	if err != nil || len(hf.Rows) != 1 || hf.Rows[0].El != 4 {
		t.Errorf("seven columns, no trailing comma: %+v, %v", hf, err)
	}
}

// Files that are not Horizons tables are skipped wherever the manifest lists
// them, not only after the last table.
func TestLoadHorizonsSkipsOtherFiles(t *testing.T) {
	dir := makeCache(t, map[string]string{
		"a_notes.txt":                        "not a table",
		"horizons_denver_hourly_airless.txt": horizonsTable(false, "10"),
	})
	m, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	hfs, err := loadHorizons(dir, m)
	if err != nil || len(hfs) != 1 || hfs[0].Site.Key != "denver" {
		t.Errorf("loadHorizons = %d files, %v; want Denver's table", len(hfs), err)
	}
}

// A quantity with no samples in a band still reports the bands after it.
func TestReportKeepsLaterBandsAfterAnEmptyOne(t *testing.T) {
	dir := makeCache(t, map[string]string{"horizons_denver_hourly_airless.txt": horizonsTable(false, "-3")})
	var b strings.Builder
	if err := report(&b, dir); err != nil {
		t.Fatal(err)
	}
	if want := "| " + QElGeo + " | el < 0° | 1 |"; !strings.Contains(b.String(), want) {
		t.Errorf("report lacks %q:\n%s", want, b.String())
	}
}

// With the cache in testdata, every site-day agrees with USNO, and the report
// says so instead of listing mismatches.
func TestReportStatesAgreement(t *testing.T) {
	var b strings.Builder
	if err := report(&b, testDir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "Event presence (incl. polar day/night) agrees with USNO for every site-day.") {
		t.Error("report lacks the agreement line")
	}
	if strings.Contains(b.String(), "mismatches") {
		t.Error("report lists mismatches where there are none")
	}
}
