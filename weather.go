package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Place struct {
	Name   string  `json:"name,omitempty"`
	Region string  `json:"region,omitempty"`
	Lat    float64 `json:"lat,omitempty"`
	Lon    float64 `json:"lon,omitempty"`
}

func (p Place) key() string { return fmt.Sprintf("%s/%.3f,%.3f", p.Name, p.Lat, p.Lon) }

func (p Place) seed() uint32 {
	h := fnv.New32a()
	h.Write([]byte(p.key()))
	return h.Sum32()
}

// Conditions are metric; conversion happens at display time.
type Conditions struct {
	Temp, Feels   float64 // Celsius
	Cloud         float64 // 0..1
	Wind, WindDir float64 // km/h, degrees the wind blows from
	Code          int     // WMO weather code
}

type Forecast struct {
	Now    Conditions
	Start  time.Time // time of Hourly[0]
	Hourly []Conditions
	Zone   *time.Location
}

// At interpolates the hourly forecast, clamping to its ends.
func (f *Forecast) At(t time.Time) Conditions {
	if len(f.Hourly) == 0 {
		return f.Now
	}
	pos := clamp(t.Sub(f.Start).Hours(), 0, float64(len(f.Hourly)-1))
	i := int(pos)
	a, b := f.Hourly[i], f.Hourly[min(i+1, len(f.Hourly)-1)]
	k := pos - float64(i)
	c := a
	if k >= 0.5 {
		c = b
	}
	c.Temp = lerp(a.Temp, b.Temp, k)
	c.Feels = lerp(a.Feels, b.Feels, k)
	c.Cloud = lerp(a.Cloud, b.Cloud, k)
	c.Wind = lerp(a.Wind, b.Wind, k)
	return c
}

type Source interface {
	Find(query string) (Place, error)
	Forecast(Place) (*Forecast, error)
}

var defaultPlaces = []Place{
	{"Reykjavik", "Iceland", 64.147, -21.942},
	{"Nairobi", "Kenya", -1.286, 36.817},
	{"Tokyo", "Japan", 35.690, 139.692},
	{"New York", "United States", 40.714, -74.006},
}

type openMeteo struct{}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func getJSON(base string, q url.Values, out any) error {
	resp, err := httpClient.Get(base + "?" + q.Encode())
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the full URL does not fit in a pane
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("weather service returned %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

type geoResult struct {
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Admin1      string  `json:"admin1"`
}

func (openMeteo) Find(query string) (Place, error) {
	name, region, _ := strings.Cut(query, ",")
	name, region = strings.TrimSpace(name), strings.TrimSpace(region)
	var out struct {
		Results []geoResult `json:"results"`
	}
	q := url.Values{"name": {name}, "count": {"50"}, "language": {"en"}, "format": {"json"}}
	if err := getJSON("https://geocoding-api.open-meteo.com/v1/search", q, &out); err != nil {
		return Place{}, err
	}
	return pick(out.Results, query, region)
}

// pick returns the first result in region, which may be a country, a country
// code or the start of a state or province name.
func pick(results []geoResult, query, region string) (Place, error) {
	region = strings.ToLower(region)
	for _, r := range results {
		if region != "" && !strings.EqualFold(r.CountryCode, region) &&
			!strings.HasPrefix(strings.ToLower(r.Admin1), region) &&
			!strings.HasPrefix(strings.ToLower(r.Country), region) {
			continue
		}
		where := r.Country
		if r.CountryCode == "US" && r.Admin1 != "" {
			where = r.Admin1
		}
		return Place{r.Name, where, r.Latitude, r.Longitude}, nil
	}
	return Place{}, fmt.Errorf("no place found for %q", query)
}

type meteoResponse struct {
	Offset   int    `json:"utc_offset_seconds"`
	Timezone string `json:"timezone_abbreviation"`
	Current  struct {
		Temp    float64 `json:"temperature_2m"`
		Feels   float64 `json:"apparent_temperature"`
		Cloud   float64 `json:"cloud_cover"`
		Wind    float64 `json:"wind_speed_10m"`
		WindDir float64 `json:"wind_direction_10m"`
		Code    int     `json:"weather_code"`
	} `json:"current"`
	Hourly struct {
		Time    []int64   `json:"time"`
		Temp    []float64 `json:"temperature_2m"`
		Feels   []float64 `json:"apparent_temperature"`
		Cloud   []float64 `json:"cloud_cover"`
		Wind    []float64 `json:"wind_speed_10m"`
		WindDir []float64 `json:"wind_direction_10m"`
		Code    []int     `json:"weather_code"`
	} `json:"hourly"`
}

func (openMeteo) Forecast(p Place) (*Forecast, error) {
	const fields = "temperature_2m,apparent_temperature,cloud_cover,wind_speed_10m,wind_direction_10m,weather_code"
	q := url.Values{
		"latitude":      {fmt.Sprintf("%.4f", p.Lat)},
		"longitude":     {fmt.Sprintf("%.4f", p.Lon)},
		"current":       {fields},
		"hourly":        {fields},
		"timezone":      {"auto"},
		"timeformat":    {"unixtime"},
		"past_days":     {"1"},
		"forecast_days": {"5"},
	}
	var r meteoResponse
	if err := getJSON("https://api.open-meteo.com/v1/forecast", q, &r); err != nil {
		return nil, err
	}
	return r.forecast()
}

func (r *meteoResponse) forecast() (*Forecast, error) {
	h, n := r.Hourly, len(r.Hourly.Time)
	if n == 0 || len(h.Temp) != n || len(h.Feels) != n || len(h.Cloud) != n ||
		len(h.Wind) != n || len(h.WindDir) != n || len(h.Code) != n {
		return nil, errors.New("incomplete forecast from weather service")
	}
	c := r.Current
	f := &Forecast{
		Now:   Conditions{c.Temp, c.Feels, c.Cloud / 100, c.Wind, c.WindDir, c.Code},
		Start: time.Unix(h.Time[0], 0),
		Zone:  time.FixedZone(r.Timezone, r.Offset),
	}
	for i := range n {
		f.Hourly = append(f.Hourly, Conditions{h.Temp[i], h.Feels[i], h.Cloud[i] / 100, h.Wind[i], h.WindDir[i], h.Code[i]})
	}
	return f, nil
}

type Precip int

const (
	Dry Precip = iota
	Rain
	Snow
)

// Sky is what a WMO weather code means for the renderer.
type Sky struct {
	Label     string
	Precip    Precip
	Intensity float64 // 0..1
	Fog       bool
	Thunder   bool
}

func skyFor(code int) Sky {
	switch code {
	case 0:
		return Sky{Label: "Clear"}
	case 1:
		return Sky{Label: "Mostly clear"}
	case 2:
		return Sky{Label: "Partly cloudy"}
	case 3:
		return Sky{Label: "Overcast"}
	case 45, 48:
		return Sky{Label: "Fog", Fog: true}
	case 51, 53, 55:
		return Sky{Label: "Drizzle", Precip: Rain, Intensity: 0.2}
	case 56, 57:
		return Sky{Label: "Freezing drizzle", Precip: Rain, Intensity: 0.2}
	case 61:
		return Sky{Label: "Light rain", Precip: Rain, Intensity: 0.35}
	case 63:
		return Sky{Label: "Rain", Precip: Rain, Intensity: 0.6}
	case 65:
		return Sky{Label: "Heavy rain", Precip: Rain, Intensity: 1}
	case 66, 67:
		return Sky{Label: "Freezing rain", Precip: Rain, Intensity: 0.5}
	case 71:
		return Sky{Label: "Light snow", Precip: Snow, Intensity: 0.35}
	case 73:
		return Sky{Label: "Snow", Precip: Snow, Intensity: 0.6}
	case 75:
		return Sky{Label: "Heavy snow", Precip: Snow, Intensity: 1}
	case 77:
		return Sky{Label: "Snow grains", Precip: Snow, Intensity: 0.25}
	case 80, 81:
		return Sky{Label: "Showers", Precip: Rain, Intensity: 0.5}
	case 82:
		return Sky{Label: "Violent showers", Precip: Rain, Intensity: 1}
	case 85, 86:
		return Sky{Label: "Snow showers", Precip: Snow, Intensity: 0.6}
	case 95:
		return Sky{Label: "Thunderstorm", Precip: Rain, Intensity: 0.8, Thunder: true}
	case 96, 99:
		return Sky{Label: "Thunder and hail", Precip: Rain, Intensity: 1, Thunder: true}
	}
	return Sky{Label: fmt.Sprintf("Code %d", code)}
}

// demoSource invents weather so wmux can run offline.
type demoSource struct{}

var demoPlaces = []Place{
	{"Stormhaven", "thunderstorm", 52, 0},
	{"Frostwick", "snow", 60, 25},
	{"Clearwater", "clear", 34, -118},
	{"Mistral Bay", "fog", -34, 151},
}

func (demoSource) Find(query string) (Place, error) {
	h := Place{Name: query}.seed()
	return Place{query, "demo", float64(h%120) - 60, float64(h/120%360) - 180}, nil
}

func (demoSource) Forecast(p Place) (*Forecast, error) {
	codes := map[string]int{"thunderstorm": 95, "snow": 73, "clear": 1, "fog": 45}
	code, ok := codes[p.Region]
	if !ok {
		code = []int{0, 2, 3, 45, 63, 73, 95}[p.seed()%7]
	}
	base := Conditions{Temp: 16, Feels: 15, Cloud: 0.8, Wind: 22, WindDir: 250, Code: code}
	switch {
	case skyFor(code).Precip == Snow:
		base.Temp, base.Feels = -4, -9
	case code < 3:
		base.Cloud = 0.25 * float64(code)
	}
	f := &Forecast{
		Now:   base,
		Start: time.Now().Truncate(time.Hour).Add(-24 * time.Hour),
		Zone:  time.FixedZone("demo", int(math.Round(p.Lon/15))*3600),
	}
	for i := range 120 {
		c := base
		hour := f.Start.Add(time.Duration(i) * time.Hour).In(f.Zone).Hour()
		c.Temp += 4 * math.Sin(float64(hour-9)/24*2*math.Pi)
		f.Hourly = append(f.Hourly, c)
	}
	return f, nil
}
