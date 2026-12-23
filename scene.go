package main

import (
	"fmt"
	"math"
	"time"
)

var (
	white = hex(0xf4f6fb)
	dim   = hex(0xc3cad8)
)

// Scene is everything needed to draw one pane.
type Scene struct {
	Place      Place
	Forecast   *Forecast
	Cond       Conditions
	When       time.Time // the moment shown
	Clock      float64   // animation clock, in seconds
	Fahrenheit bool
	Calm       bool
}

func hash(a, b, c uint32) float64 {
	h := a*0x9E3779B1 ^ b*0x85EBCA77 ^ c*0xC2B2AE3D
	h = (h ^ h>>15) * 0x2C1B3C6D
	h = (h ^ h>>12) * 0x297A2D39
	return float64(h^h>>15) / (1 << 32)
}

func noise(x, y float64, seed uint32) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := uint32(int64(fx)), uint32(int64(fy))
	kx, ky := smooth(0, 1, x-fx), smooth(0, 1, y-fy)
	return lerp(
		lerp(hash(ix, iy, seed), hash(ix+1, iy, seed), kx),
		lerp(hash(ix, iy+1, seed), hash(ix+1, iy+1, seed), kx), ky)
}

func fbm(x, y float64, seed uint32) float64 {
	return 0.55*noise(x, y, seed) + 0.3*noise(x*2.1, y*2.1, seed+1) + 0.15*noise(x*4.3, y*4.3, seed+2)
}

var skyStops = []struct {
	elev     float64
	top, low RGB
}{
	{-18, hex(0x05070f), hex(0x0d1428)},
	{-8, hex(0x0c1533), hex(0x2b2c58)},
	{-2, hex(0x24356b), hex(0xd0694f)},
	{4, hex(0x3f6cab), hex(0xf5a962)},
	{14, hex(0x3b82cd), hex(0xa9d3ee)},
	{40, hex(0x2470c4), hex(0x8cc6f0)},
}

func skyColors(elev float64) (top, low RGB) {
	if elev <= skyStops[0].elev {
		return skyStops[0].top, skyStops[0].low
	}
	for i := 1; i < len(skyStops); i++ {
		a, b := skyStops[i-1], skyStops[i]
		if elev < b.elev {
			k := (elev - a.elev) / (b.elev - a.elev)
			return a.top.mix(b.top, k), a.low.mix(b.low, k)
		}
	}
	last := skyStops[len(skyStops)-1]
	return last.top, last.low
}

func (s *Scene) draw(w, h int) *Canvas {
	c := newCanvas(w, h)
	if w < 1 || h < 1 {
		return c
	}
	sky := skyFor(s.Cond.Code)
	seed := s.Place.seed()
	sun := sunAt(s.When, s.Place.Lat, s.Place.Lon)
	moon := moonAt(s.When, s.Place.Lat, s.Place.Lon)
	day := smooth(-8, 8, sun.Elev)
	cover := s.Cond.Cloud
	if sky.Precip != Dry {
		cover = max(cover, 0.7)
	}
	if sky.Thunder {
		cover = 1
	}
	H := h * 2
	horizon := float64(H) * 0.88

	// Sky and stars.
	top, low := skyColors(sun.Elev)
	gray := hex(0x11141d).mix(hex(0x8b98a8), day)
	top, low = top.mix(gray, cover*0.7), low.mix(gray, cover*0.6)
	starry := (1 - smooth(-14, -5, sun.Elev)) * (1 - cover*0.85)
	for y := range H {
		row := top.mix(low, math.Pow(float64(y)/horizon, 1.4))
		for x := range w {
			c.px[y*w+x] = row
			if starry > 0.02 && float64(y) < horizon*0.9 {
				if v := hash(uint32(x), uint32(y), seed); v < 0.012 {
					twinkle := 0.65 + 0.35*math.Sin(s.Clock*1.7+v*5e4)
					c.blend(x, y, white, starry*twinkle*(0.4+v*50))
				}
			}
		}
	}

	radius := clamp(float64(min(w, H))*0.08, 2, 9)
	s.drawMoon(c, moon, radius, horizon, day)
	s.drawSun(c, sun, radius, horizon, cover)

	// Screen direction the wind pushes things. The viewer faces the equator,
	// so east is on the left in the northern hemisphere.
	push := -math.Sin(s.Cond.WindDir * rad)
	if s.Place.Lat >= 0 {
		push = -push
	}
	drift := push * s.Cond.Wind

	s.drawClouds(c, cover, day, sky, drift, horizon, seed)
	if sky.Thunder && !s.Calm {
		s.drawLightning(c, horizon, seed)
	}
	s.drawSkyline(c, sky, day, low, horizon, seed)
	if sky.Fog {
		fog := hex(0x3a4150).mix(hex(0xc4ccd4), day)
		for y := range H {
			for x := range w {
				n := fbm(float64(x)*0.03-s.Clock*0.08, float64(y)*0.12, seed)
				c.blend(x, y, fog, 0.25+0.75*n*smooth(0, horizon, float64(y)))
			}
		}
	}
	s.drawPrecip(c, sky, drift, day, seed)
	out := outlook(s.Forecast, s.Cond, s.When)
	s.drawRoom(c, out.Level, seed)
	s.drawText(c, sky, out)
	return c
}

// project maps a sky position to pixels for a viewer facing the equator.
func (s *Scene) project(b Body, w int, horizon float64) (x, y float64) {
	facing := 180.0
	if s.Place.Lat < 0 {
		facing = 0
	}
	rel := math.Mod(b.Az-facing+540, 360) - 180
	return float64(w) * (0.5 + rel/240), horizon * (1 - 0.88*math.Sin(b.Elev*rad))
}

func (s *Scene) drawSun(c *Canvas, sun Body, r, horizon, cover float64) {
	if sun.Elev < -4 {
		return
	}
	cx, cy := s.project(sun, c.W, horizon)
	col := hex(0xff8a4c).mix(hex(0xfff3c4), smooth(0, 25, sun.Elev))
	vis := 1 - cover*0.75
	for y := range c.H * 2 {
		for x := range c.W {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / r
			if d < 5 {
				c.blend(x, y, col, vis*max(smooth(1.15, 0.85, d), 0.4*math.Pow(1-d/5, 2)))
			}
		}
	}
}

func (s *Scene) drawMoon(c *Canvas, moon Body, r, horizon, day float64) {
	if moon.Elev < -2 {
		return
	}
	cx, cy := s.project(moon, c.W, horizon)
	phase := moonPhase(s.When)
	k := math.Cos(2 * math.Pi * phase)
	vis := 1 - 0.75*day
	for y := range c.H * 2 {
		for x := range c.W {
			nx, ny := (float64(x)-cx)/r, (float64(y)-cy)/r
			if nx*nx+ny*ny > 1 {
				continue
			}
			if s.Place.Lat < 0 {
				nx = -nx // the lit side is mirrored south of the equator
			}
			limb := math.Sqrt(1 - ny*ny)
			lit := nx > k*limb
			if phase > 0.5 {
				lit = nx < -k*limb
			}
			if lit {
				c.blend(x, y, hex(0xe9e6d8), vis*(0.85+0.15*noise(nx*3+9, ny*3+9, 7)))
			} else {
				c.blend(x, y, hex(0x2a3044), 0.5*vis)
			}
		}
	}
}

func (s *Scene) drawClouds(c *Canvas, cover, day float64, sky Sky, drift, horizon float64, seed uint32) {
	if cover < 0.05 {
		return
	}
	light, shadow := hex(0x2b3145).mix(hex(0xf2f5f9), day), hex(0x151926).mix(hex(0x9aa6b5), day)
	if sky.Precip != Dry {
		light, shadow = light.mix(hex(0x59626f), 0.55*day), shadow.mix(hex(0x3c444f), 0.6*day)
	}
	if sky.Thunder {
		light, shadow = light.mix(hex(0x2a303c), 0.6), shadow.mix(hex(0x1a1e28), 0.6)
	}
	edge := 0.78 - cover*0.83
	for y := range int(horizon) {
		fade := 1 - smooth(horizon*0.45, horizon*0.85, float64(y))
		if fade == 0 {
			break
		}
		for x := range c.W {
			u := float64(x)*0.045 - s.Clock*drift*0.004
			n := fbm(u, float64(y)*0.13, seed)
			if a := smooth(edge, edge+0.2, n) * fade; a > 0 {
				c.blend(x, y, shadow.mix(light, smooth(0.3, 0.7, n)), a*0.92)
			}
		}
	}
}

func (s *Scene) drawLightning(c *Canvas, horizon float64, seed uint32) {
	const period = 4.0
	n := uint32(s.Clock / period)
	since := s.Clock - float64(n)*period - hash(n, 1, seed)*(period-1)
	if since < 0 || since > 0.35 || hash(n, 2, seed) < 0.35 {
		return
	}
	k := 1 - since/0.35
	for i := range c.px {
		c.px[i] = c.px[i].mix(hex(0xbfc8ff), 0.28*k)
	}
	x := float64(c.W) * (0.15 + 0.7*hash(n, 3, seed))
	for y := int(horizon * 0.2); y < int(horizon); y++ {
		x += (hash(n, uint32(y), seed) - 0.5) * 3.2
		c.blend(int(x), y, white, k)
		c.blend(int(x)+1, y, hex(0xaab4ff), 0.45*k)
	}
}

func (s *Scene) drawSkyline(c *Canvas, sky Sky, day float64, haze RGB, horizon float64, seed uint32) {
	H := c.H * 2
	night := 1 - day
	for layer := range uint32(2) {
		col := hex(0x0a0d16).mix(hex(0x46546a), day)
		height := 0.20
		if layer == 0 {
			col, height = col.mix(haze, 0.45), 0.32
		}
		for x, i := -int(hash(layer, 0, seed)*6), uint32(1); x < c.W; i++ {
			bw := 4 + int(hash(i, layer, seed+10)*7)
			bh := int(horizon * height * (0.25 + 0.75*hash(i, layer, seed+11)))
			roof := int(horizon) - bh
			for bx := x; bx < x+bw; bx++ {
				for y := roof; y < H; y++ {
					c.blend(bx, y, col, 1)
					window := (bx-x)%2 == 1 && bx < x+bw-1 && (y-roof)%3 == 2 && y < H-2
					if window && hash(uint32(bx+64), uint32(y), seed+uint32(s.When.Unix()/1800)) < 0.42 {
						c.blend(bx, y, hex(0xffcf7a), night*(0.4+0.4*float64(layer)))
					}
				}
				if sky.Precip == Snow {
					c.blend(bx, roof, hex(0x9aa5ba).mix(white, day), 0.9)
				}
			}
			if bw > 7 && hash(i, layer, seed+12) < 0.5 { // antenna with a beacon
				mast := x + bw/2
				for y := roof - 3; y < roof; y++ {
					c.blend(mast, y, col, 1)
				}
				if night > 0.5 && math.Mod(s.Clock+float64(i), 2) < 1 {
					c.blend(mast, roof-3, hex(0xff4d4d), 0.9)
				}
			}
			x += bw + int(hash(i, layer, seed+13)*2)
		}
	}
}

func (s *Scene) drawPrecip(c *Canvas, sky Sky, drift, day float64, seed uint32) {
	if sky.Precip == Dry {
		return
	}
	W, H := float64(c.W), float64(c.H*2)
	count := int(W * H * 0.028 * sky.Intensity)
	for i := range uint32(count) {
		depth := hash(i, 1, seed) // 1 is nearest
		x0, y0 := hash(i, 2, seed)*W, hash(i, 3, seed)*H
		if sky.Precip == Snow {
			y := math.Mod(y0+s.Clock*(3+5*depth), H)
			x := x0 + math.Sin(s.Clock*0.9+float64(i))*1.5 + s.Clock*drift*0.12*(0.4+depth)
			c.blend(int(wrap(x, W)), int(y), white, 0.45+0.5*depth)
			continue
		}
		slant := clamp(drift*0.012, -0.8, 0.8)
		y := math.Mod(y0+s.Clock*(35+35*depth), H)
		x := x0 + y*slant
		col := hex(0x5f78a0).mix(hex(0xc8dcf2), 0.3+0.7*day)
		for t := range 2 + int(depth*3) {
			c.blend(int(wrap(x-float64(t)*slant, W)), int(y)-t, col, 0.2+0.35*depth)
		}
	}
}

func wrap(v, n float64) float64 {
	v = math.Mod(v, n)
	if v < 0 {
		v += n
	}
	return v
}

func (s *Scene) temp(c float64) string {
	if s.Fahrenheit {
		return fmt.Sprintf("%.0f°F", c*9/5+32)
	}
	return fmt.Sprintf("%.0f°C", c)
}

var compass = []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}

func (s *Scene) drawText(c *Canvas, sky Sky, out Outlook) {
	const shade = 0.4
	speed, unit := s.Cond.Wind, "km/h"
	if s.Fahrenheit {
		speed, unit = speed*0.621371, "mph"
	}
	dir := compass[int(math.Round(s.Cond.WindDir/45))%8]

	x := c.print(1, 0, " "+s.Place.Name+" ", white, true, shade)
	if s.Place.Region != "" && x+len(s.Place.Region) < c.W {
		c.print(x, 0, s.Place.Region+" ", dim, false, shade)
	}
	c.print(1, 1, fmt.Sprintf(" %s  %s ", s.temp(s.Cond.Temp), sky.Label), white, false, shade)
	c.print(1, 2, " "+out.Headline+" ", out.Level.light(), true, shade+0.15)
	if c.H >= 8 {
		c.print(1, 3, s.When.In(s.Forecast.Zone).Format(" Mon 15:04 "), dim, false, shade)
	}
	if c.H >= 10 {
		c.print(1, 4, fmt.Sprintf(" feels %s  wind %s %.0f %s ", s.temp(s.Cond.Feels), dir, speed, unit), dim, false, shade)
	}
	s.drawStrip(c, shade)
}

// drawStrip shows the hours from When: precipitation as equalizer bars over a
// line of temperature. It uses the space left of the desk.
func (s *Scene) drawStrip(c *Canvas, shade float64) {
	hours := 24
	if !roomFits(c) {
		return
	}
	free := c.W - roomW*roomScale(c) - 1
	if free < hours {
		hours = 12
	}
	if free < hours {
		return
	}
	temps := make([]float64, hours)
	lo, hi := math.Inf(1), math.Inf(-1)
	bottom := c.H - 1
	for i := range hours {
		h := s.Forecast.At(s.When.Add(time.Duration(i) * time.Hour))
		if i == 0 {
			h = s.Cond
		}
		temps[i] = h.Temp
		lo, hi = min(lo, h.Temp), max(hi, h.Temp)

		// 16 levels over two cells; 8 mm an hour fills them.
		level := math.Sqrt(clamp(h.Amount/8, 0, 1)) * 16
		if level > 0 {
			level = max(level, 2)
			if !s.Calm {
				kick := math.Exp(-3 * math.Mod(s.Clock*beat+hash(uint32(i), 5, 0)*0.3, 1))
				level -= 1.5 * (1 - kick)
			}
		}
		col := hex(0x2f8bea).mix(hex(0x8adfff), h.Chance)
		if skyFor(h.Code).Precip == Snow {
			col = white
		}
		n := int(math.Ceil(level))
		c.print(1+i, bottom-2, block(n-8), col, false, shade+0.2)
		if n == 0 {
			c.print(1+i, bottom-1, "▁", hex(0x3a4660), false, shade+0.2)
		} else {
			c.print(1+i, bottom-1, block(n), col, false, shade+0.2)
		}
	}
	for i, t := range temps {
		c.print(1+i, bottom, "▀", tempColor(t), false, 1)
	}
	label := fmt.Sprintf("%dh %s to %s", hours, s.degrees(lo), s.degrees(hi))
	c.print(1, bottom-3, fmt.Sprintf("%-*s", hours, label), dim, false, shade+0.2)
}

// block is a bar n eighths of a cell high.
func block(n int) string { return string([]rune(" ▁▂▃▄▅▆▇█")[max(0, min(8, n))]) }
