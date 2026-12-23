package main

import (
	"math"
	"path/filepath"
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
	m.savePath = filepath.Join(t.TempDir(), "wmux", "session.json")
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
	m.help = true
	for w := range 20 {
		for h := range 12 {
			m.w, m.h = w, h
			m.View()
		}
	}
}
