package main

import (
	"fmt"
	"math"
	"time"
)

const (
	panelW    = 42
	largeW    = 100
	largeH    = 30
	panelDays = 5
)

func isLarge(w, h int) bool { return w >= largeW && h >= largeH }

// Day summarizes one calendar day in the city's own time zone.
type Day struct {
	Date   time.Time
	Lo, Hi float64
	Code   int // the most severe of the day; WMO codes rise with severity
}

func (f *Forecast) days(from time.Time, n int) []Day {
	var days []Day
	first := from.In(f.Zone).Format(time.DateOnly)
	for i, c := range f.Hourly {
		t := f.Start.Add(time.Duration(i) * time.Hour).In(f.Zone)
		date := t.Format(time.DateOnly)
		if date < first {
			continue
		}
		if len(days) == 0 || days[len(days)-1].Date.Format(time.DateOnly) != date {
			if len(days) == n {
				break
			}
			days = append(days, Day{t, c.Temp, c.Temp, c.Code})
		}
		d := &days[len(days)-1]
		d.Lo, d.Hi, d.Code = min(d.Lo, c.Temp), max(d.Hi, c.Temp), max(d.Code, c.Code)
	}
	return days
}

func tempColor(c float64) RGB {
	cold, mild, hot := hex(0x5aa9ff), hex(0xe8eef7), hex(0xff8f3d)
	if c < 12 {
		return cold.mix(mild, (c+8)/20)
	}
	return mild.mix(hot, (c-12)/20)
}

// drawPanel is the right-hand column of a large pane: days, then the map.
func (s *Scene) drawPanel(h int, rain *RainMap, status string) *Canvas {
	c := newCanvas(panelW, h)
	for i := range c.px {
		c.px[i] = hex(0x0a0d15)
	}
	accent := hex(0x5cc8ff)
	c.print(1, 0, "next days", accent, true, 0)

	days := s.Forecast.days(s.When, panelDays)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, d := range days {
		lo, hi = min(lo, d.Lo), max(hi, d.Hi)
	}
	const barX, barW = 26, 11
	for i, d := range days {
		y := i + 1
		sky := skyFor(d.Code)
		col := dim
		if severe(Conditions{Code: d.Code}) != "" {
			col = Severe.light()
		} else if sky.Precip != Dry {
			col = hex(0x8adfff)
		}
		c.print(1, y, d.Date.Format("Mon"), white, true, 0)
		c.print(5, y, sky.Label, col, false, 0)
		c.print(barX-5, y, fmt.Sprintf("%4s", s.degrees(d.Lo)), dim, false, 0)
		for x := range barW {
			t := lerp(lo, hi, (float64(x)+0.5)/barW)
			tone, half := hex(0x1a2130), (hi-lo)/barW/2
			if t >= d.Lo-half && t <= d.Hi+half {
				tone = tempColor(t)
			}
			c.print(barX+x, y, "▬", tone, false, 0)
		}
		c.print(barX+barW, y, fmt.Sprintf("%4s", s.degrees(d.Hi)), white, false, 0)
	}

	top := panelDays + 2
	x := c.print(1, top, "modeled precip", accent, true, 0) + 1
	if rain == nil {
		c.print(1, top+2, status, dim, false, 0)
		return c
	}
	peak := drawMap(c, Rect{0, top + 1, panelW, h - top - 1}, rain, s.When, s.Clock, s.Calm)
	if max(peak.Rain, peak.Snow, peak.Ice) < traceMM {
		c.print(x, top, "none nearby", dim, false, 0)
		return c
	}
	for _, k := range []struct {
		name string
		seen bool
		col  RGB
	}{
		{"rain", peak.Rain >= traceMM, rainStops[1].col},
		{"snow", peak.Snow >= traceMM, snowStops[2].col},
		{"ice", peak.Ice >= traceMM, iceStops[1].col},
		{"storm", peak.Storm > 0.5, rainStops[3].col},
	} {
		if k.seen {
			x = c.print(x, top, "■", k.col, false, 0)
			x = c.print(x, top, k.name+" ", dim, false, 0)
		}
	}
	return c
}

func (s *Scene) degrees(c float64) string {
	if s.Fahrenheit {
		c = c*9/5 + 32
	}
	return fmt.Sprintf("%.0f°", math.Round(c)+0) // +0 turns -0 into 0
}
