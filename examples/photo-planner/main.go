// Command photo-planner prints the golden-hour and blue-hour windows for a
// location and date.
//
// Golden hour here is the sun between -0.833 deg (sunrise/sunset) and +6 deg;
// blue hour is the sun between -6 deg and -4 deg, from solar.Crossings.
//
//	go run ./examples/photo-planner
//	go run ./examples/photo-planner -lat 36.06 -lon -112.14 -tz America/Phoenix -date 2026-10-10
package main

import (
	"flag"
	"fmt"
	"log"
	"time"
	_ "time/tzdata"

	"github.com/agentic-work/solar"
)

func main() {
	lat := flag.Float64("lat", 47.6062, "latitude")
	lon := flag.Float64("lon", -122.3321, "longitude")
	tz := flag.String("tz", "America/Los_Angeles", "IANA time zone")
	date := flag.String("date", "2026-09-01", "date YYYY-MM-DD")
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
	ev := solar.DayEvents(day, *lat, *lon)
	if ev.PolarDay || ev.PolarNight {
		fmt.Println("no sunrise or sunset on this day")
		return
	}
	fmt.Printf("%s at %.4f, %.4f (%s)\n\n", *date, *lat, *lon, *tz)

	morning, evening := blueHours(day, *lat, *lon)
	window("morning blue hour  ", morning[0], morning[1])
	// When the sun never reaches +6° the whole day is golden hour.
	if ev.GoldenAM.IsZero() {
		window("golden hour all day", ev.Sunrise, ev.Sunset)
	} else {
		window("morning golden hour", ev.Sunrise, ev.GoldenAM)
	}
	fmt.Printf("solar noon           %s (sun %.1f° up)\n", ev.SolarNoon.Format("15:04"), ev.NoonElevation)
	window("evening golden hour", ev.GoldenPM, ev.Sunset)
	window("evening blue hour  ", evening[0], evening[1])
}

// window prints one from-to line, or nothing when either end does not occur
// that day.
func window(label string, from, to time.Time) {
	if from.IsZero() || to.IsZero() {
		return
	}
	fmt.Printf("%s  %s - %s\n", label, from.Format("15:04"), to.Format("15:04"))
}

// blueHours returns the morning and evening windows where the geometric sun
// elevation is between -6 and -4 degrees; either is zero-valued when it does
// not happen that day.
func blueHours(day time.Time, lat, lon float64) (morning, evening [2]time.Time) {
	up6, down6 := solar.Crossings(day, lat, lon, -6)
	up4, down4 := solar.Crossings(day, lat, lon, -4)
	return [2]time.Time{up6, up4}, [2]time.Time{down4, down6}
}
