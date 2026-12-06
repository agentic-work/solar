package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testDir = "testdata"

func mustManifest(t *testing.T) []ManifestEntry {
	t.Helper()
	m, err := loadManifest(testDir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// USNO returns "time": null for polar phenomena; the parser must not panic
// and must report polar day / polar night (raw files cached 2026-10-04).
func TestParseUSNOPolar(t *testing.T) {
	cases := []struct {
		file                 string
		polarDay, polarNight bool
		wantRise, wantSet    bool
	}{
		{"usno_tromso_2026-06-21.json", true, false, false, false},
		{"usno_tromso_2026-12-21.json", false, true, false, false},
		{"usno_tromso_2026-03-20.json", false, false, true, true},
		{"usno_anchorage_2026-06-21.json", false, false, true, true},
	}
	for _, c := range cases {
		b, err := os.ReadFile(filepath.Join(testDir, c.file))
		if err != nil {
			t.Fatal(err)
		}
		u, err := parseUSNO(b, c.file[len(c.file)-15:len(c.file)-5])
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if u.PolarDay != c.polarDay || u.PolarNight != c.polarNight {
			t.Errorf("%s: polarDay=%v polarNight=%v, want %v %v",
				c.file, u.PolarDay, u.PolarNight, c.polarDay, c.polarNight)
		}
		if !u.Rise.IsZero() != c.wantRise || !u.Set.IsZero() != c.wantSet {
			t.Errorf("%s: rise=%v set=%v", c.file, u.Rise, u.Set)
		}
	}
}

// Published thresholds (README, docs/ACCURACY.md): sky position within 0.03°
// when the sun is more than 5° up, and sunrise/sunset within 60 s of USNO at
// non-polar sites.
func TestPositionAccuracyAbove5Deg(t *testing.T) {
	hfs, err := loadHorizons(testDir, mustManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	res := compareHorizons(hfs)
	const maxDeg = 0.03
	// Azimuth is asserted on-sky (Δaz·cos el): raw Δaz diverges as el → 90°
	// (worst raw case: Quito 2026-09-24 17:00Z at el 88.47°). Raw Δaz is
	// reported in the tables, not hidden.
	for _, q := range []string{QElGeo, QAzSky, QSep, QElRefr} {
		s := res[q][0]
		if s.N == 0 {
			t.Fatalf("%s: no samples above 5°", q)
		}
		if s.MaxAbs >= maxDeg {
			t.Errorf("%s (el > 5°): max |err| %.5f° ≥ %.2f° at %s", q, s.MaxAbs, maxDeg, s.WorstAt)
		}
	}
}

func TestRiseSetWithin60s(t *testing.T) {
	rs, err := loadRiseSet(testDir, mustManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	st, _, mm := RiseSetStats(rs)
	if st.N < 30 {
		t.Fatalf("only %d non-polar rise/set comparisons", st.N)
	}
	if st.MaxAbs > 60 {
		t.Errorf("sunrise/sunset max |Δ| %.0f s > 60 s at %s", st.MaxAbs, st.WorstAt)
	}
	for _, m := range mm {
		t.Errorf("event presence mismatch: %s", m)
	}
}

func TestParseHorizonsRejectsGarbage(t *testing.T) {
	for name, body := range map[string]string{
		"empty":     "",
		"no header": "$$SOE\n 2026-Jan-01 00:00:00.000, , , 1, 2, 3, 4,\n$$EOE\n",
		"bad row": "Atmos refraction: NO\nCenter geodetic : 255.01, 39.74, 1.6 {x}\n" +
			"$$SOE\n 2026-Jan-01 00:00:00.000, , , abc, 2, 3, 4,\n$$EOE\n",
		"short row": "Atmos refraction: NO\nCenter geodetic : 255.01, 39.74, 1.6 {x}\n" +
			"$$SOE\n 2026-Jan-01 00:00:00.000, 1\n$$EOE\n",
		"bad site": "Atmos refraction: NO\nCenter geodetic : east, north {x}\n",
	} {
		if _, err := parseHorizons(name, strings.NewReader(body)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
	hf, err := parseHorizons("ok", strings.NewReader("Atmos refraction: YES\n"+
		"Center geodetic : 255.01, 39.74, 1.6 {x}\n$$SOE\n"+
		" 2026-Jan-01 00:00:00.000, , , 1.5, 2.5, 3.5, 4.5,\n$$EOE\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !hf.Refract || math.Abs(hf.Lon+104.99) > 1e-9 || len(hf.Rows) != 1 || hf.Rows[0].El != 4.5 {
		t.Errorf("parsed %+v", hf)
	}
}

func TestParseUSNOErrors(t *testing.T) {
	if _, err := parseUSNO([]byte(`{"error": "Invalid date"}`), "2026-01-01"); err == nil {
		t.Error("USNO error field ignored")
	}
	if _, err := parseUSNO([]byte(`not json`), "2026-01-01"); err == nil {
		t.Error("invalid JSON accepted")
	}
}

func TestSiteOf(t *testing.T) {
	if s, err := siteOf("usno_quito_2026-03-20.json"); err != nil || s.Key != "quito" {
		t.Errorf("siteOf: %v, %v", s, err)
	}
	for _, bad := range []string{"manifest.json", "usno_mars_2026-03-20.json"} {
		if _, err := siteOf(bad); err == nil {
			t.Errorf("siteOf(%q) accepted", bad)
		}
	}
}

func TestReportRenders(t *testing.T) {
	var b strings.Builder
	if err := report(&b, testDir); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"### Position vs JPL Horizons", "### Sunrise / sunset vs USNO", "Sunrise + sunset"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("report lacks %q", want)
		}
	}
}

// Every cached file is the one the harness would request today (same name
// and URL), has its fetch time, and is byte-for-byte the size recorded when
// it was downloaded.
func TestManifestProvenance(t *testing.T) {
	m := mustManifest(t)
	js := jobs()
	if len(m) != len(js) {
		t.Fatalf("manifest has %d entries, want %d", len(m), len(js))
	}
	for i, e := range m {
		if e.File != js[i].file || e.URL != js[i].url {
			t.Errorf("entry %d: %s %s, want %s %s", i, e.File, e.URL, js[i].file, js[i].url)
		}
		if _, err := time.Parse(time.RFC3339, e.FetchedUTC); err != nil {
			t.Errorf("%s: fetch time: %v", e.File, err)
		}
		if _, err := readCached(testDir, e); err != nil {
			t.Error(err)
		}
	}
}

func TestReadCachedRejectsSizeMismatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("abc\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readCached(dir, ManifestEntry{File: "x.txt", Bytes: 4}); err == nil {
		t.Error("a 5-byte file recorded as 4 bytes was accepted")
	}
	if _, err := readCached(dir, ManifestEntry{File: "x.txt", Bytes: 5}); err != nil {
		t.Error(err)
	}
}

func TestReportReturnsWriteError(t *testing.T) {
	if err := report(failWriter{}, testDir); !errors.Is(err, errWrite) {
		t.Errorf("err = %v, want errWrite", err)
	}
}

var errWrite = errors.New("write failed")

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }
