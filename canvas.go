package main

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

type RGB struct{ R, G, B float64 } // 0..255

func hex(v uint32) RGB { return RGB{float64(v >> 16), float64(v >> 8 & 255), float64(v & 255)} }

func (a RGB) mix(b RGB, k float64) RGB {
	k = clamp(k, 0, 1)
	return RGB{lerp(a.R, b.R, k), lerp(a.G, b.G, k), lerp(a.B, b.B, k)}
}

func lerp(a, b, k float64) float64     { return a + (b-a)*k }
func clamp(v, lo, hi float64) float64  { return max(lo, min(hi, v)) }
func smooth(lo, hi, v float64) float64 { v = clamp((v-lo)/(hi-lo), 0, 1); return v * v * (3 - 2*v) }

const wideTail rune = -1 // second cell of a double-width rune

type glyph struct {
	ch   rune // 0 means the cell shows its two pixels
	fg   RGB
	bold bool
}

// Canvas is a grid of cells, each holding two stacked pixels and optionally a
// character drawn over them.
type Canvas struct {
	W, H int
	px   []RGB // W by 2H
	text []glyph
}

func newCanvas(w, h int) *Canvas {
	return &Canvas{w, h, make([]RGB, w*h*2), make([]glyph, w*h)}
}

func (c *Canvas) blend(x, y int, col RGB, k float64) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H*2 {
		return
	}
	p := &c.px[y*c.W+x]
	*p = p.mix(col, k)
}

func (c *Canvas) fillCell(x, y int, col RGB) {
	c.blend(x, y*2, col, 1)
	c.blend(x, y*2+1, col, 1)
}

// print writes s at a cell position, clipped to the canvas, and returns the
// column after it. Control characters are dropped. shade darkens the pixels
// behind the text to keep it readable.
func (c *Canvas) print(x, y int, s string, fg RGB, bold bool, shade float64) int {
	for _, r := range s {
		w := runewidth.RuneWidth(r)
		if w == 0 {
			continue
		}
		if x < 0 || y < 0 || y >= c.H || x+w > c.W {
			return x
		}
		for i := range w {
			c.blend(x+i, y*2, RGB{}, shade)
			c.blend(x+i, y*2+1, RGB{}, shade)
			c.text[y*c.W+x+i] = glyph{wideTail, fg, bold}
		}
		c.text[y*c.W+x].ch = r
		x += w
	}
	return x
}

func (c *Canvas) blit(src *Canvas, x0, y0 int) {
	for y := range src.H {
		copy(c.text[(y0+y)*c.W+x0:], src.text[y*src.W:(y+1)*src.W])
	}
	for y := range src.H * 2 {
		copy(c.px[(y0*2+y)*c.W+x0:], src.px[y*src.W:(y+1)*src.W])
	}
}

// String encodes the canvas as truecolor ANSI, emitting only color changes.
func (c *Canvas) String() string {
	var b strings.Builder
	b.Grow(c.W * c.H * 12)
	for y := range c.H {
		if y > 0 {
			b.WriteByte('\n')
		}
		fg, bg, bold := [3]uint8{}, [3]uint8{}, false
		first := true
		set := func(kind int, cur *[3]uint8, col RGB) {
			v := [3]uint8{uint8(col.R), uint8(col.G), uint8(col.B)}
			if first || *cur != v {
				fmt.Fprintf(&b, "\x1b[%d;2;%d;%d;%dm", kind, v[0], v[1], v[2])
				*cur = v
			}
		}
		for x := range c.W {
			top, bot := c.px[y*2*c.W+x], c.px[(y*2+1)*c.W+x]
			g := c.text[y*c.W+x]
			if g.ch == wideTail {
				continue
			}
			if g.ch == 0 {
				g.ch, g.fg = '▀', top
				if top == bot {
					g.ch = ' '
				}
			} else {
				bot = top.mix(bot, 0.5)
			}
			set(38, &fg, g.fg)
			set(48, &bg, bot)
			first = false
			if g.bold != bold {
				bold = g.bold
				if bold {
					b.WriteString("\x1b[1m")
				} else {
					b.WriteString("\x1b[22m")
				}
			}
			b.WriteRune(g.ch)
		}
		b.WriteString("\x1b[0m")
	}
	return b.String()
}
