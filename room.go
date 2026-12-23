package main

import "math"

// The person at the desk, in profile, facing a monitor seen edge-on.
//
//	M monitor  S screen  # body  h head  f, g, o light falling off
//	d desk edge  D desk  k keys  B, W can
var (
	roomDesk = []string{
		".....MS................o###.........",
		".....MS..............oo######.......",
		".....MS.............oo########......",
		".....MS...BB.......oo##########.....",
		"....MM....WW.....ooo###########.....",
		"...MMMM...BB.kkkffo#############....",
		"dddddddddddddddddddd############....",
		"DDDDDDDDDDDDDDDDDDDD############....",
	}
	roomChair = []string{
		".....MS.............................",
		".....MS...................o##.......",
		".....MS...................o##.......",
		".....MS...BB..............o##.......",
		"....MM....WW..............o##.......",
		"...MMMM...BB.kkkk.........o##.......",
		"dddddddddddddddddddd......o##.......",
		"DDDDDDDDDDDDDDDDDDDD..o######.......",
	}
	roomHeads = [][]string{
		{ // hood up
			".......................o###.........",
			".....................oo######.......",
			".....MS.............o#########......",
			".....MS.............fg########......",
			".....MS.............ffg#######......",
			".....MS............fffg#######......",
			".....MS.............ffg######.......",
			".....MS.............ffg#####........",
			".....MS..............fg####.........",
		},
		{ // short hair, headphones
			"......................HHHH..........",
			".....................hhhhhH.........",
			".....MS.............ohhhhhhH........",
			".....MS.............ffghhHHh........",
			".....MS.............ffggHHHH........",
			".....MS............fffggHHHH........",
			".....MS.............ffgg#HHh........",
			".....MS.............ffgg##..........",
			".....MS...............gg#...........",
		},
		{ // long hair
			"......................hhhh..........",
			".....................hhhhhhh........",
			".....MS.............ohhhhhhhh.......",
			".....MS.............ffghhhhhh.......",
			".....MS.............ffgghhhhhh......",
			".....MS............fffgghhhhhh......",
			".....MS.............ffgghhhhhh......",
			".....MS.............ffg#hhhhhh......",
			".....MS...............g#hhhhh.......",
		},
	}
)

const (
	roomW, roomH = 36, 17 // sprite size in pixels
	beat         = 130.0 / 60
)

func (l Level) light() RGB {
	return [...]RGB{hex(0x8adfff), hex(0xffae2b), hex(0xff3d3d)}[l]
}

// glow is the monitor's brightness: a kick on every beat.
func (s *Scene) glow() float64 {
	if s.Calm {
		return 0.9
	}
	return 0.8 + 0.2*math.Exp(-4*math.Mod(s.Clock*beat, 1))
}

func roomFits(c *Canvas) bool { return c.W >= 44 && c.H >= 12 }

func roomScale(c *Canvas) int { return max(1, min(c.W/70, c.H*2/40)) }

// drawRoom puts the desk in the lower right corner. Panes too small for it get
// a strip of the same light along the bottom.
func (s *Scene) drawRoom(c *Canvas, level Level, seed uint32) {
	light, glow := level.light(), s.glow()
	H := c.H * 2
	if !roomFits(c) {
		for i := range 3 {
			for x := range c.W {
				c.blend(x, H-1-i, light, glow*(0.8-0.28*float64(i)))
			}
		}
		return
	}

	scale := roomScale(c)
	x0, y0 := c.W-roomW*scale, H-roomH*scale

	// Light spilling from the screen toward the viewer's right.
	cx, cy := float64(x0+7*scale), float64(y0+7*scale)
	reach := 20 * float64(scale)
	for y := range H {
		for x := int(cx); x < c.W; x++ {
			dx, dy := float64(x)-cx, (float64(y)-cy)*1.3
			d := math.Hypot(dx, dy) / reach
			if d < 1 {
				// The screen lights what it faces, fading toward its edges.
				facing := smooth(0, 0.8, dx/math.Hypot(dx, max(0, math.Abs(dy)-6*float64(scale))+1))
				c.blend(x, y, light, 0.38*glow*facing*(1-d)*(1-d))
			}
		}
	}

	dark := hex(0x07090f)
	tones := map[byte]RGB{
		'M': hex(0x12161f),
		'S': light.mix(white, 0.45*glow),
		'#': dark,
		'h': dark.mix(light, 0.07),
		'H': hex(0x232a38).mix(light, 0.15),
		'f': dark.mix(light, 0.9*glow),
		'g': dark.mix(light, 0.42*glow),
		'o': dark.mix(light, 0.3*glow),
		'k': dark.mix(light, 0.35*glow),
		'd': hex(0x161b26).mix(light, 0.4*glow),
		'D': hex(0x0b0e16),
		'B': hex(0x0a5bd0).mix(light, 0.15),
		'W': hex(0xeef6ff).mix(light, 0.15),
	}
	head := roomHeads[int(hash(seed, 1, 99)*float64(len(roomHeads)))]
	desk := roomDesk
	away := false
	if hour := s.When.In(s.Forecast.Zone).Hour(); hour >= 6 && hour < 12 {
		desk, away = roomChair, true
	}
	for y := range roomH * scale {
		row := y / scale
		line := ""
		if row < len(head) {
			line = head[row]
			if away {
				line = line[:8] // monitor only
			}
		} else {
			line = desk[row-len(head)]
		}
		for x := range len(line) * scale {
			if col, ok := tones[line[x/scale]]; ok {
				c.blend(x0+x, y0+y, col, 1)
			}
		}
	}
}
