package solar

import "time"

// Events are the notable sun times for one local calendar day. Zero time.Time
// means the event does not occur that day (polar day/night). Each time is the
// first such event on that calendar date, so a dusk or sunset that falls after
// local midnight is on the next date's Events and precedes its dawn or
// sunrise; DayEvents has examples.
type Events struct {
	Date          time.Time     `json:"date"` // start of the local date: midnight unless a zone change skipped it
	SolarNoon     time.Time     `json:"solarNoon"`
	Sunrise       time.Time     `json:"sunrise"` // upper limb at -0.833 deg
	Sunset        time.Time     `json:"sunset"`
	CivilDawn     time.Time     `json:"civilDawn"` // -6 deg
	CivilDusk     time.Time     `json:"civilDusk"`
	NauticalDawn  time.Time     `json:"nauticalDawn"` // -12 deg
	NauticalDusk  time.Time     `json:"nauticalDusk"`
	AstroDawn     time.Time     `json:"astroDawn"` // -18 deg
	AstroDusk     time.Time     `json:"astroDusk"`
	GoldenAM      time.Time     `json:"goldenAmEnd"`   // sun reaches +6 deg (morning golden hour ends)
	GoldenPM      time.Time     `json:"goldenPmStart"` // sun drops to +6 deg (evening golden hour starts)
	DayLength     time.Duration `json:"dayLength"`     // time above -0.833 deg (whole day on polar day, 0 polar night)
	NoonElevation float64       `json:"noonElevation"` // degrees
	NoonAzimuth   float64       `json:"noonAzimuth"`   // degrees
	PolarDay      bool          `json:"polarDay"`
	PolarNight    bool          `json:"polarNight"`
}

// Sample is one point along a sun path.
type Sample struct {
	Time      time.Time `json:"time"`
	Azimuth   float64   `json:"azimuth"`
	Elevation float64   `json:"elevation"`
}

// DaySummary is one row of a yearly table.
type DaySummary struct {
	Date          time.Time     `json:"date"` // first instant of the local date, as in Events
	Sunrise       time.Time     `json:"sunrise"`
	Sunset        time.Time     `json:"sunset"`
	SolarNoon     time.Time     `json:"solarNoon"`
	DayLength     time.Duration `json:"dayLength"`
	NoonElevation float64       `json:"noonElevation"`
	PolarDay      bool          `json:"polarDay"`
	PolarNight    bool          `json:"polarNight"`
}
