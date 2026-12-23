package main

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

const (
	mapGrid = 11  // points along each side of the grid
	mapSpan = 5.5 // degrees of latitude from edge to edge
)

// RainMap is modeled precipitation on a square grid centered on a place.
type RainMap struct {
	Lat, Lon float64
	Start    time.Time
	Hours    [][]Fall // each hour, by grid point, rows from the south
}

// Fall is precipitation by type, in mm of water over an hour. Keeping the
// types apart lets them blend into each other between grid points.
type Fall struct {
	Rain, Snow, Ice float64
	Storm           float64 // 1 at a point with thunder
}

func fallFor(code int, mm float64) Fall {
	switch code {
	case 56, 57, 66, 67:
		return Fall{Ice: mm}
	}
	sky := skyFor(code)
	if sky.Precip == Snow {
		return Fall{Snow: mm}
	}
	f := Fall{Rain: mm}
	if sky.Thunder {
		f.Storm = 1
	}
	return f
}

func (a Fall) lerp(b Fall, k float64) Fall {
	return Fall{lerp(a.Rain, b.Rain, k), lerp(a.Snow, b.Snow, k), lerp(a.Ice, b.Ice, k), lerp(a.Storm, b.Storm, k)}
}

// lonScale is how many degrees of longitude cover the distance of one degree
// of latitude. It is capped so that maps near the poles stay finite.
func lonScale(lat float64) float64 { return 1 / max(0.15, math.Cos(lat*rad)) }

// mapPoints lists the grid's coordinates in the order RainMap.Hours uses.
func mapPoints(p Place) (lats, lons []float64) {
	for j := range mapGrid {
		for i := range mapGrid {
			lat := p.Lat + (float64(j)/(mapGrid-1)-0.5)*mapSpan
			lon := p.Lon + (float64(i)/(mapGrid-1)-0.5)*mapSpan*lonScale(p.Lat)
			lats = append(lats, clamp(lat, -90, 90))
			lons = append(lons, wrap(lon+180, 360)-180)
		}
	}
	return lats, lons
}

// at samples the map at (u, v), each 0..1 from the southwest corner.
func (m *RainMap) at(t time.Time, u, v float64) Fall {
	h := clamp(t.Sub(m.Start).Hours(), 0, float64(len(m.Hours)-1))
	i := int(h)
	return bilinear(m.Hours[i], u, v).lerp(bilinear(m.Hours[min(i+1, len(m.Hours)-1)], u, v), h-float64(i))
}

func bilinear(g []Fall, u, v float64) Fall {
	x, y := clamp(u, 0, 1)*(mapGrid-1), clamp(v, 0, 1)*(mapGrid-1)
	i, j := min(int(x), mapGrid-2), min(int(y), mapGrid-2)
	kx, ky, k := x-float64(i), y-float64(j), j*mapGrid+i
	return g[k].lerp(g[k+1], kx).lerp(g[k+mapGrid].lerp(g[k+mapGrid+1], kx), ky)
}

func (openMeteo) RainMap(p Place) (*RainMap, error) {
	lats, lons := mapPoints(p)
	var la, lo []string
	for i := range lats {
		la = append(la, fmt.Sprintf("%.2f", lats[i]))
		lo = append(lo, fmt.Sprintf("%.2f", lons[i]))
	}
	var r []struct {
		Hourly struct {
			Time   []int64   `json:"time"`
			Amount []float64 `json:"precipitation"`
			Code   []int     `json:"weather_code"`
		} `json:"hourly"`
	}
	q := url.Values{
		"latitude":      {strings.Join(la, ",")},
		"longitude":     {strings.Join(lo, ",")},
		"hourly":        {"precipitation,weather_code"},
		"timezone":      {"GMT"},
		"timeformat":    {"unixtime"},
		"past_days":     {"2"},
		"forecast_days": {"5"},
	}
	if err := getJSON("https://api.open-meteo.com/v1/forecast", q, &r); err != nil {
		return nil, err
	}
	if len(r) != len(lats) || len(r[0].Hourly.Time) == 0 {
		return nil, errors.New("incomplete map from weather service")
	}
	m := &RainMap{Lat: p.Lat, Lon: p.Lon, Start: time.Unix(r[0].Hourly.Time[0], 0)}
	for h := range r[0].Hourly.Time {
		row := make([]Fall, len(r))
		for i := range r {
			if n := len(r[0].Hourly.Time); len(r[i].Hourly.Amount) != n || len(r[i].Hourly.Code) != n {
				return nil, errors.New("incomplete map from weather service")
			}
			row[i] = fallFor(r[i].Hourly.Code[h], r[i].Hourly.Amount[h])
		}
		m.Hours = append(m.Hours, row)
	}
	return m, nil
}

func (demoSource) RainMap(p Place) (*RainMap, error) {
	m := &RainMap{Lat: p.Lat, Lon: p.Lon, Start: time.Now().Truncate(time.Hour).Add(-48 * time.Hour)}
	for h := range 168 {
		row := make([]Fall, 0, mapGrid*mapGrid)
		for j := range mapGrid {
			for i := range mapGrid {
				n := fbm(float64(i)*0.35-float64(h)*0.22, float64(j)*0.35+float64(h)*0.05, p.seed())
				mm := 60 * math.Pow(max(0, n-0.45), 1.5)
				// Snow in the north, a band of ice, then rain with storms.
				code := 63
				switch north := float64(j) + 2*noise(float64(i)*0.4, float64(h)*0.1, 1); {
				case north > 7:
					code = 73
				case north > 6:
					code = 66
				case mm > 5:
					code = 95
				}
				row = append(row, fallFor(code, mm))
			}
		}
		m.Hours = append(m.Hours, row)
	}
	return m, nil
}

type stop struct {
	mm  float64
	col RGB
}

// Snow reaches full brightness at far less water than rain does: 3 mm is
// roughly 3 cm of snow in an hour.
var (
	rainStops = []stop{
		{0.1, hex(0x123a6b)}, {1, hex(0x1f7be0)}, {4, hex(0x8adfff)}, {10, hex(0xffae2b)}, {25, hex(0xff3d3d)},
	}
	snowStops = []stop{{0.05, hex(0x4b4668)}, {0.5, hex(0x9a90c8)}, {1.5, hex(0xd6d0f0)}, {3, hex(0xffffff)}}
	iceStops  = []stop{{0.05, hex(0x7a1f5c)}, {1, hex(0xff4fb0)}, {4, hex(0xffa6dc)}}
)

func ramp(stops []stop, mm float64) RGB {
	for i := 1; i < len(stops); i++ {
		if a, b := stops[i-1], stops[i]; mm < b.mm {
			return a.col.mix(b.col, (mm-a.mm)/(b.mm-a.mm))
		}
	}
	return stops[len(stops)-1].col
}

const traceMM = 0.05 // below this a type is not worth listing in the key

// color mixes the types by share. Opacity fades in the lightest amounts.
func (f Fall) color() (RGB, float64) {
	total := f.Rain + f.Snow + f.Ice
	if total <= 0 {
		return RGB{}, 0
	}
	col := ramp(rainStops, total).mix(ramp(snowStops, total), f.Snow/total)
	return col.mix(ramp(iceStops, total), f.Ice/total), smooth(0.02, 0.3, total)
}

// drawMap fills the pixels of r, given in cells, with the map at time t. Storm
// cells flicker with clock unless calm is set. It returns the most of each type
// on the map.
func drawMap(c *Canvas, r Rect, m *RainMap, t time.Time, clock float64, calm bool) (peak Fall) {
	w, h := r.W, r.H*2
	if w < 2 || h < 2 {
		return peak
	}
	step := 1 / float64(max(w, h)-1) // map units per pixel, equal both ways
	left, top := 0.5-float64(w-1)/2*step, 0.5+float64(h-1)/2*step
	plot := func(x, y int, col RGB, k float64) {
		if x >= 0 && y >= 0 && x < w && y < h {
			c.blend(r.X+x, r.Y*2+y, col, k)
		}
	}
	for y := range h {
		for x := range w {
			plot(x, y, hex(0x070a12), 1)
			f := m.at(t, left+float64(x)*step, top-float64(y)*step)
			peak.Rain, peak.Snow = max(peak.Rain, f.Rain), max(peak.Snow, f.Snow)
			peak.Ice, peak.Storm = max(peak.Ice, f.Ice), max(peak.Storm, f.Storm)
			col, k := f.color()
			plot(x, y, col, k)
			if f.Storm > 0.5 && !calm && hash(uint32(x/2), uint32(y/2), uint32(clock*2)) < 0.08 {
				plot(x, y, white, 0.6)
			}
		}
	}

	spanLon := mapSpan * lonScale(m.Lat)
	for _, o := range outlines() {
		col, k := hex(0x9fb0c8), 0.6
		if o.border {
			col, k = hex(0x7a879c), 0.35
		}
		if o.nor < m.Lat-mapSpan/2 || o.south > m.Lat+mapSpan/2 {
			continue
		}
		for _, turn := range []float64{-360, 0, 360} {
			if o.east+turn < m.Lon-spanLon/2 || o.west+turn > m.Lon+spanLon/2 {
				continue
			}
			var px, py float64
			for i, p := range o.pts {
				x := ((p[0]+turn-m.Lon)/spanLon + 0.5 - left) / step
				y := (top - (p[1]-m.Lat)/mapSpan - 0.5) / step
				if i > 0 && max(x, px) >= 0 && min(x, px) < float64(w) && max(y, py) >= 0 && min(y, py) < float64(h) {
					// Step along the longer axis, skipping the shared endpoint.
					n := int(max(math.Abs(x-px), math.Abs(y-py))) + 1
					for s := range n {
						f := float64(s) / float64(n)
						plot(int(math.Round(lerp(px, x, f))), int(math.Round(lerp(py, y, f))), col, k)
					}
				}
				px, py = x, y
			}
		}
	}
	for _, d := range [][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		plot(w/2+d[0], h/2+d[1], white, 1)
	}
	return peak
}
