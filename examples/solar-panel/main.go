// Command solar-panel estimates how much direct sunlight a fixed, tilted
// panel catches over a day, and finds the tilt that catches the most.
// It uses only sun geometry (cosine of the angle of incidence, clear sky, no
// atmosphere model), which is enough to compare tilts and orientations.
//
//	go run ./examples/solar-panel
//	go run ./examples/solar-panel -lat 51.5 -lon -0.13 -date 2026-12-21
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/agentic-work/solar"
)

const (
	d2r  = math.Pi / 180
	step = 5 * time.Minute
)

// incidence returns cos(angle of incidence) of sunlight on a panel tilted
// tilt degrees from horizontal, facing panelAz degrees clockwise from north.
func incidence(sunAz, sunEl, tilt, panelAz float64) float64 {
	z := (90 - sunEl) * d2r
	c := math.Cos(z)*math.Cos(tilt*d2r) + math.Sin(z)*math.Sin(tilt*d2r)*math.Cos((sunAz-panelAz)*d2r)
	return math.Max(0, c)
}

// exposure integrates cos(incidence) over the daylight samples, in
// "equivalent hours of perpendicular sun".
func exposure(daylight []solar.Sample, tilt, panelAz float64) float64 {
	sum := 0.0
	for _, s := range daylight {
		sum += incidence(s.Azimuth, s.Elevation, tilt, panelAz) * step.Hours()
	}
	return sum
}

// bestTilt maximises exposure over tilt in [0, 90] by golden-section search.
// Daily exposure is a sum of clipped cosines of tilt, which is unimodal on
// that interval for a panel facing the equator; for other azimuths the
// search may settle on a lower peak.
func bestTilt(daylight []solar.Sample, panelAz float64) (tilt, hours float64) {
	invPhi := (math.Sqrt(5) - 1) / 2
	f := func(t float64) float64 { return exposure(daylight, t, panelAz) }
	a, b := 0.0, 90.0
	c, d := b-invPhi*(b-a), a+invPhi*(b-a)
	fc, fd := f(c), f(d)
	for b-a > 0.05 {
		if fc > fd {
			b, d, fd = d, c, fc
			c = b - invPhi*(b-a)
			fc = f(c)
		} else {
			a, c, fc = c, d, fd
			d = a + invPhi*(b-a)
			fd = f(d)
		}
	}
	tilt = (a + b) / 2
	return tilt, f(tilt)
}

func main() {
	lat := flag.Float64("lat", 39.74, "latitude")
	lon := flag.Float64("lon", -104.99, "longitude")
	date := flag.String("date", "2026-03-20", "date YYYY-MM-DD (UTC calendar day)")
	az := flag.Float64("azimuth", 180, "panel azimuth, degrees clockwise from north (default: face the equator)")
	flag.Parse()

	day, err := time.Parse("2006-01-02", *date)
	if err != nil {
		log.Fatal(err)
	}
	panelAz := *az
	azSet := false
	flag.Visit(func(f *flag.Flag) { azSet = azSet || f.Name == "azimuth" })
	if !azSet && *lat < 0 {
		panelAz = 0 // southern hemisphere: face north
	}

	// The sun's path does not depend on the panel, so sample it once.
	var daylight []solar.Sample
	for _, s := range solar.Path(day, *lat, *lon, step) {
		if s.Elevation > 0 {
			daylight = append(daylight, s)
		}
	}

	fmt.Printf("site %.2f, %.2f on %s, panel facing %.0f°\n\n", *lat, *lon, *date, panelAz)
	fmt.Println("tilt  equivalent full-sun hours")
	for tilt := 0.0; tilt <= 90; tilt += 15 {
		fmt.Printf("%3.0f°  %5.2f h\n", tilt, exposure(daylight, tilt, panelAz))
	}
	tilt, hours := bestTilt(daylight, panelAz)
	fmt.Printf("\nbest tilt for this day: %.1f° (%.2f h)\n", tilt, hours)
}
