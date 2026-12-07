// Command sunrise-table prints a week of sunrise and sunset times for a few
// cities, each in its own time zone.
//
//	go run ./examples/sunrise-table
//	go run ./examples/sunrise-table -start 2026-12-18 -days 7
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"text/tabwriter"
	"time"
	_ "time/tzdata"

	"github.com/agentic-work/solar"
)

type city struct {
	name     string
	lat, lon float64
	tz       string
}

var cities = []city{
	{"Denver", 39.74, -104.99, "America/Denver"},
	{"London", 51.5074, -0.1278, "Europe/London"},
	{"Sydney", -33.8688, 151.2093, "Australia/Sydney"},
	{"Tromsø", 69.6492, 18.9553, "Europe/Oslo"},
	{"Quito", -0.1807, -78.4678, "America/Guayaquil"},
}

func main() {
	start := flag.String("start", "2026-06-18", "first date, YYYY-MM-DD")
	days := flag.Int("days", 7, "number of days")
	flag.Parse()

	first, err := time.Parse("2006-01-02", *start)
	if err != nil {
		log.Fatal(err)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "city\tdate\tsunrise\tsunset\tday length")
	for _, c := range cities {
		loc, err := time.LoadLocation(c.tz)
		if err != nil {
			log.Fatal(err)
		}
		for i := 0; i < *days; i++ {
			// Noon, not midnight: a zone that starts DST at midnight has none that day.
			day := time.Date(first.Year(), first.Month(), first.Day()+i, 12, 0, 0, 0, loc)
			ev := solar.DayEvents(day, c.lat, c.lon)
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", c.name, day.Format("Mon 02 Jan"),
				hhmm(ev.Sunrise, ev.PolarDay, ev.PolarNight), hhmm(ev.Sunset, ev.PolarDay, ev.PolarNight),
				ev.DayLength.Round(time.Minute))
		}
	}
	if err := tw.Flush(); err != nil {
		log.Fatal(err)
	}
}

func hhmm(t time.Time, polarDay, polarNight bool) string {
	switch {
	case polarDay:
		return "(up all day)"
	case polarNight:
		return "(down all day)"
	case t.IsZero():
		return "--"
	}
	return t.Format("15:04 MST")
}
