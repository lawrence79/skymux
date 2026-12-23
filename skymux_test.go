package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLayoutCoversAreaExactlyOnce(t *testing.T) {
	root := tile(append(defaultPlaces, demoPlaces[0]), true)
	area := Rect{0, 0, 81, 23}
	hits := map[[2]int]int{}
	mark := func(r Rect) {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				hits[[2]int{x, y}]++
			}
		}
	}
	panes := map[*Node]Rect{}
	root.layout(area, panes, mark)
	for _, r := range panes {
		mark(r)
	}
	if len(hits) != area.W*area.H {
		t.Fatalf("covered %d cells, want %d", len(hits), area.W*area.H)
	}
	for at, n := range hits {
		if n != 1 {
			t.Fatalf("cell %v covered %d times", at, n)
		}
	}
}

// The scrub range must stay inside what the forecast request covers.
func TestForecastInterpolatesAndClamps(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	f := Forecast{Start: start, Hourly: []Conditions{{Temp: 10, Code: 0}, {Temp: 20, Code: 63}}}
	for _, tc := range []struct {
		after time.Duration
		temp  float64
		code  int
	}{
		{-time.Hour, 10, 0},
		{15 * time.Minute, 12.5, 0},
		{45 * time.Minute, 17.5, 63},
		{9 * time.Hour, 20, 63},
	} {
		got := f.At(start.Add(tc.after))
		if got.Temp != tc.temp || got.Code != tc.code {
			t.Errorf("At(%v) = %v/%d, want %v/%d", tc.after, got.Temp, got.Code, tc.temp, tc.code)
		}
	}
}

func TestAstronomyMatchesKnownEvents(t *testing.T) {
	// March 2024 equinox, solar noon at Greenwich: due south, 90-51.48 up.
	sun := sunAt(time.Date(2024, 3, 20, 12, 7, 0, 0, time.UTC), 51.48, 0)
	if math.Abs(sun.Elev-38.6) > 0.5 || math.Abs(sun.Az-180) > 1 {
		t.Errorf("equinox noon sun = %+v", sun)
	}
	// Total solar eclipse of 2024-04-08, seen from Mazatlan at 18:10 UTC: the
	// moon covers the sun.
	at := time.Date(2024, 4, 8, 18, 10, 0, 0, time.UTC)
	s, m := sunAt(at, 23.2, -106.4), moonAt(at, 23.2, -106.4)
	if math.Abs(s.Elev-m.Elev) > 2 || math.Abs(s.Az-m.Az) > 3 {
		t.Errorf("eclipse: sun %+v, moon %+v", s, m)
	}
	if p := moonPhase(time.Date(2024, 4, 23, 23, 49, 0, 0, time.UTC)); math.Abs(p-0.5) > 0.02 {
		t.Errorf("full moon phase = %v", p)
	}
}

func TestPickHonorsRegion(t *testing.T) {
	results := []geoResult{
		{Name: "Paris", Country: "France", CountryCode: "FR", Admin1: "Île-de-France"},
		{Name: "Paris", Country: "United States", CountryCode: "US", Admin1: "Texas"},
	}
	for region, want := range map[string]string{"": "France", "texas": "Texas", "us": "Texas"} {
		if p, err := pick(results, "Paris", region); err != nil || p.Region != want {
			t.Errorf("region %q: got %+v, %v", region, p, err)
		}
	}
	if _, err := pick(results, "Paris, Peru", "Peru"); err == nil {
		t.Error("expected no match in Peru")
	}
}

func TestSplitCloseAndRestoreSession(t *testing.T) {
	m := newModel(demoSource{})
	m.root = tile(defaultPlaces[:1], true)
	m.focus = m.root
	m.savePath = filepath.Join(t.TempDir(), "skymux", "session.json")
	m.w, m.h = 100, 30

	press := func(k tea.KeyMsg) {
		if _, cmd := m.Update(k); cmd != nil {
			m.Update(cmd())
		}
	}
	runes := func(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

	press(runes("%"))
	press(runes("Oslo"))
	press(tea.KeyMsg{Type: tea.KeyEnter})
	saved, err := loadSession(m.savePath)
	if err != nil || len(saved.leaves()) != 2 || saved.leaves()[1].Place.Name != "Oslo" {
		t.Fatalf("saved session = %+v, %v", saved, err)
	}
	if m.focus.Place.Name != "Oslo" {
		t.Fatalf("focus on %q after split", m.focus.Place.Name)
	}

	press(runes("x"))
	if !m.root.leaf() || m.focus != m.root || m.root.Place.Name != defaultPlaces[0].Name {
		t.Fatalf("after close: root %+v", m.root)
	}
}

func TestCancelledSearchIsIgnored(t *testing.T) {
	m := newModel(demoSource{})
	m.root = tile(defaultPlaces[:1], true)
	m.focus = m.root
	m.prompt, m.input = promptReplace, []rune("Oslo")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.key("e")
	m.Update(cmd())
	if m.focus.Place.Name == "Oslo" || m.prompt == promptNone {
		t.Fatal("result of a cancelled search was applied")
	}
}

func TestTinyTerminalDoesNotPanic(t *testing.T) {
	m := newModel(demoSource{})
	m.root = tile(demoPlaces, true)
	m.focus = m.root.leaves()[0]
	for _, p := range demoPlaces {
		f, err := m.src.Forecast(p)
		m.receive(forecastMsg{p.key(), f, err}, time.Now())
	}
	for w := range 20 {
		for h := range 12 {
			m.help = !m.help
			m.w, m.h = w, h
			m.View()
		}
	}
	// Either side of each size tier, alone in the window and with a map.
	m.root = m.root.leaves()[0]
	m.focus = m.root
	rain, err := m.src.RainMap(m.root.Place)
	m.Update(rainMapMsg{m.root.Place.key(), rain, err})
	for _, size := range [][2]int{{43, 13}, {44, 13}, {49, 13}, {61, 14}, {99, 31}, {100, 30}, {100, 31}, {240, 80}} {
		m.w, m.h = size[0], size[1]
		m.View()
	}
}

func TestOutlook(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	from := start.Add(24 * time.Hour)
	for _, tc := range []struct {
		name  string
		edit  func(h []Conditions) // index 24 is the present
		level Level
		want  string
	}{
		{"nothing", func(h []Conditions) {}, Calm, "steady for 12h"},
		{"rain starts", func(h []Conditions) { h[27].Code = 61 }, Change, "rain in 3h"},
		{"rain stops", func(h []Conditions) { h[24].Code, h[25].Code = 63, 63 }, Calm, "rain stops in 2h"},
		{"rain stops, then a freeze", func(h []Conditions) { h[24].Code, h[29].Temp, h[5].Temp = 63, 0, 0 }, Change, "freezing in 5h"},
		{"rain turns to snow", func(h []Conditions) {
			for i := 24; i < len(h); i++ {
				h[i].Code = 63
			}
			h[28].Code = 73
		}, Change, "turning to snow in 4h"},
		{"later storm beats sooner rain", func(h []Conditions) { h[26].Code, h[30].Code = 61, 95 }, Severe, "thunderstorm in 6h"},
		{"gusts", func(h []Conditions) { h[29].Gust = severeGust }, Severe, "damaging wind in 5h"},
		{"beyond the window", func(h []Conditions) { h[37].Code = 95 }, Calm, "steady for 12h"},
		{"freeze", func(h []Conditions) { h[28].Temp, h[4].Temp = 0, 0 }, Change, "freezing in 4h"},
		{"freeze tomorrow morning", func(h []Conditions) { h[42].Temp = -1 }, Change, "freezing in 18h"},
		{"colder than yesterday", func(h []Conditions) { h[30].Temp = 10 - coldSnap }, Change, "much colder in 6h"},
		{"colder than yesterday but warming", func(h []Conditions) {
			h[24].Temp, h[30].Temp, h[6].Temp = 6, 10, 19
		}, Calm, "steady for 12h"},
		{"as cold as every night", func(h []Conditions) { h[6].Temp, h[30].Temp = 1, 1 }, Calm, "steady for 12h"},
	} {
		h := make([]Conditions, 60)
		for i := range h {
			h[i].Temp = 10
		}
		tc.edit(h)
		got := outlook(&Forecast{Start: start, Hourly: h}, h[24], from)
		if got.Level != tc.level || got.Headline != tc.want {
			t.Errorf("%s: got %d %q, want %d %q", tc.name, got.Level, got.Headline, tc.level, tc.want)
		}
	}
}

func TestDaysFollowTheCityCalendar(t *testing.T) {
	// 20:00 UTC on the 1st is already 05:00 on the 2nd in Tokyo.
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	f := Forecast{Start: start, Zone: time.FixedZone("JST", 9*3600), Hourly: make([]Conditions, 72)}
	for i := range f.Hourly {
		f.Hourly[i].Temp = float64(i)
	}
	days := f.days(start.Add(20*time.Hour), 2)
	if len(days) != 2 || days[0].Date.Day() != 2 || days[0].Lo != 15 || days[0].Hi != 38 || days[1].Lo != 39 {
		t.Fatalf("days = %+v", days)
	}
}

func TestRainMapSampling(t *testing.T) {
	west, east := make([]Fall, mapGrid*mapGrid), make([]Fall, mapGrid*mapGrid)
	west[0].Rain, east[mapGrid-1].Rain = 8, 4 // southwest corner, then southeast
	start := time.Unix(1_700_000_000, 0)
	m := RainMap{Start: start, Hours: [][]Fall{west, east}}
	for _, tc := range []struct {
		after time.Duration
		u, v  float64
		want  float64
	}{
		{0, 0, 0, 8},
		{0, 0.05, 0, 4}, // halfway to the next point
		{0, 0, 1, 0},
		{30 * time.Minute, 0, 0, 4},
		{5 * time.Hour, 1, 0, 4},
	} {
		if got := m.at(start.Add(tc.after), tc.u, tc.v).Rain; math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("at(%v, %v, %v) = %v, want %v", tc.after, tc.u, tc.v, got, tc.want)
		}
	}
}

func TestMapPointsStayOnTheGlobe(t *testing.T) {
	for _, p := range []Place{{Name: "Fiji", Lat: -17.7, Lon: 179.5}, {Name: "Alert", Lat: 89, Lon: -62}} {
		lats, lons := mapPoints(p)
		for i := range lats {
			if math.Abs(lats[i]) > 90 || math.Abs(lons[i]) > 180 {
				t.Fatalf("%s: point %v, %v", p.Name, lats[i], lons[i])
			}
		}
	}
}

func TestKeysArrivingTogetherAllCount(t *testing.T) {
	m := newModel(demoSource{})
	m.root = tile(defaultPlaces[:1], true)
	m.focus = m.root
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("}}]")})
	if m.offset != 13*time.Hour {
		t.Fatalf("offset = %v, want 13h", m.offset)
	}
}

func TestPrecipitationTypesOnMap(t *testing.T) {
	for code, want := range map[int]Fall{
		63: {Rain: 2},
		73: {Snow: 2},
		67: {Ice: 2},
		95: {Rain: 2, Storm: 1},
	} {
		if got := fallFor(code, 2); got != want {
			t.Errorf("code %d: got %+v, want %+v", code, got, want)
		}
	}
}

// Five maps in a minute exhaust the free limit and block forecasts too.
func TestMapRequestsAreRateLimited(t *testing.T) {
	m := newModel(demoSource{})
	m.root = tile(append(defaultPlaces, demoPlaces[0]), true)
	m.zoomed = true
	m.w, m.h = 120, 40
	now := time.Now()
	for _, n := range m.root.leaves() {
		m.focus = n
		m.fetchDue(now)
	}
	if len(m.maps) != mapsPerMinute {
		t.Fatalf("%d maps requested at once, want %d", len(m.maps), mapsPerMinute)
	}
	m.fetchDue(now.Add(time.Minute))
	if len(m.maps) != mapsPerMinute+1 {
		t.Fatal("last map was not requested a minute later")
	}
}

func TestOversizedResponseIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`"` + strings.Repeat("a", maxResponse) + `"`))
	}))
	defer srv.Close()
	var out string
	if err := getJSON(srv.URL, nil, &out); err == nil {
		t.Fatalf("accepted a reply of %d bytes", len(out))
	}
}
