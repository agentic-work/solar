// Command night-geojson writes the day/night terminator and the three
// twilight bands as a GeoJSON FeatureCollection, ready to drop onto
// geojson.io, Leaflet, MapLibre or a globe.
//
//	go run ./examples/night-geojson > night.geojson
//	go run ./examples/night-geojson -time 2026-06-21T00:00:00Z > night.geojson
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"github.com/agentic-work/solar"
)

type feature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   map[string]any `json:"geometry"`
}

func main() {
	at := flag.String("time", "", "instant (RFC 3339); default now")
	flag.Parse()
	t := time.Now().UTC()
	if *at != "" {
		var err error
		if t, err = time.Parse(time.RFC3339, *at); err != nil {
			log.Fatal(err)
		}
	}

	bands := []struct {
		name string
		elev float64
	}{
		{"night (sun below horizon)", 0},
		{"civil twilight ends", -6},
		{"nautical twilight ends", -12},
		{"astronomical night", -18},
	}
	var feats []feature
	for _, b := range bands {
		rings := solar.NightPolygon(t, b.elev, 360)
		polys := make([][][][2]float64, len(rings))
		for i, r := range rings {
			polys[i] = [][][2]float64{r}
		}
		feats = append(feats, feature{
			Type:       "Feature",
			Properties: map[string]any{"name": b.name, "sunElevationBelow": b.elev, "fill-opacity": 0.2},
			Geometry:   map[string]any{"type": "MultiPolygon", "coordinates": polys},
		})
	}
	lat, lon := solar.Subsolar(t)
	feats = append(feats, feature{
		Type:       "Feature",
		Properties: map[string]any{"name": "subsolar point", "time": t.Format(time.RFC3339)},
		Geometry:   map[string]any{"type": "Point", "coordinates": []float64{lon, lat}},
	})
	collection := map[string]any{"type": "FeatureCollection", "features": feats}
	if err := json.NewEncoder(os.Stdout).Encode(collection); err != nil {
		log.Fatal(err)
	}
}
