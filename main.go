// Command skymux is a terminal multiplexer for weather: every pane is a live,
// animated window onto a different city.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	demo := flag.Bool("demo", false, "use made-up weather and no network")
	units := flag.String("units", defaultUnits(), "f or c")
	calm := flag.Bool("calm", false, "disable lightning flashes and the screen pulse")
	snapshot := flag.String("snapshot", "", "print one frame at `WxH` and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: skymux [flags] [city ...]\n\nWith no cities, skymux restores the last session.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(*demo, *units, *calm, *snapshot, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "skymux:", err)
		os.Exit(1)
	}
}

func run(demo bool, units string, calm bool, snapshot string, cities []string) error {
	units = strings.ToLower(units)
	if units != "f" && units != "c" {
		return fmt.Errorf("--units must be f or c, got %q", units)
	}

	var src Source = openMeteo{}
	if demo {
		src = demoSource{}
	}

	m := newModel(src)
	m.fahrenheit = units == "f"
	m.calm = calm

	switch {
	case len(cities) > 0:
		places := make([]Place, 0, len(cities))
		for _, c := range cities {
			p, err := src.Find(c)
			if err != nil {
				return err
			}
			places = append(places, p)
		}
		m.root = tile(places, true)
	case demo:
		m.root = tile(demoPlaces, true)
	default:
		path, err := sessionPath()
		if err != nil {
			return err
		}
		root, err := loadSession(path)
		if err != nil {
			return fmt.Errorf("reading session %s: %w", path, err)
		}
		if root == nil {
			root = tile(defaultPlaces, true)
		}
		m.root = root
		m.savePath = path
	}
	m.focus = m.root.leaves()[0]

	if snapshot != "" {
		var w, h int
		if _, err := fmt.Sscanf(snapshot, "%dx%d", &w, &h); err != nil || w < 1 || h < 2 {
			return fmt.Errorf("--snapshot wants WxH, got %q", snapshot)
		}
		for _, n := range m.root.leaves() {
			f, err := src.Forecast(n.Place)
			m.receive(forecastMsg{n.Place.key(), f, err}, time.Now())
		}
		m.w, m.h = w, h
		if isLarge(m.area().W, m.area().H) && m.root.leaf() {
			rain, err := src.RainMap(m.root.Place)
			m.Update(rainMapMsg{m.root.Place.key(), rain, err})
		}
		fmt.Println(m.View())
		return nil
	}

	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func defaultUnits() string {
	for _, k := range []string{"LC_ALL", "LC_MEASUREMENT", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.Contains(v, "_US") {
				return "f"
			}
			return "c"
		}
	}
	return "c"
}
