// Command shadow-length prints the length and direction of the shadow cast by
// a vertical pole through the day: useful for siting gardens, solar panels or
// a sundial.
//
//	go run ./examples/shadow-length
//	go run ./examples/shadow-length -height 10 -date 2026-12-21
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"time"
	_ "time/tzdata"

	"github.com/agentic-work/solar"
)

func main() {
	lat := flag.Float64("lat", 40.7128, "latitude")
	lon := flag.Float64("lon", -74.006, "longitude")
	tz := flag.String("tz", "America/New_York", "IANA time zone")
	date := flag.String("date", "2026-06-21", "date YYYY-MM-DD")
	height := flag.Float64("height", 2, "pole height in metres")
	flag.Parse()

	loc, err := time.LoadLocation(*tz)
	if err != nil {
		log.Fatal(err)
	}
	day, err := time.ParseInLocation("2006-01-02", *date, loc)
	if err != nil {
		log.Fatal(err)
	}
	// Midday selects the date even in a zone that starts DST at midnight, where
	// the parsed midnight does not exist and resolves to the evening before.
	day = day.Add(12 * time.Hour)
	fmt.Printf("shadow of a %.1f m pole, %s\n\n", *height, *date)
	fmt.Println("time   sun el   shadow    points toward")
	for _, s := range solar.Path(day, *lat, *lon, time.Hour) {
		if s.Elevation <= 1 {
			continue // shadows become unbounded near the horizon
		}
		length := *height / math.Tan(s.Elevation*math.Pi/180)
		dir := math.Mod(s.Azimuth+180, 360) // shadow points away from the sun
		fmt.Printf("%s  %5.1f°  %6.2f m  %5.1f° %s\n", s.Time.Format("15:04"), s.Elevation, length, dir, compass(dir))
	}
}

func compass(az float64) string {
	pts := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	return pts[int(math.Round(az/45))%8]
}
