package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	frameTime    = time.Second / 12
	refreshEvery = 15 * time.Minute
	// A map counts as 121 calls, one per point. The free limits are 600 calls a
	// minute and 10,000 a day, shared with forecasts.
	mapEvery      = 30 * time.Minute
	mapsPerMinute = 4
	retryEvery    = time.Minute
	minOffset     = -24 * time.Hour
	maxOffset     = 72 * time.Hour
	lapseRate     = 2 * time.Hour // forecast time per second of time-lapse
)

type (
	tickMsg     time.Time
	forecastMsg struct {
		key string
		f   *Forecast
		err error
	}
	rainMapMsg struct {
		key string
		m   *RainMap
		err error
	}
	placeMsg struct {
		id    int
		place Place
		err   error
	}
)

// fetched is the latest value from the network and the state of refreshing it.
type fetched[T any] struct {
	val     *T
	err     error
	loading bool
	next    time.Time // when to fetch again
}

func entry[T any](m map[string]*fetched[T], key string) *fetched[T] {
	if m[key] == nil {
		m[key] = &fetched[T]{}
	}
	return m[key]
}

// begin reports whether a request is due, and if so marks it started.
func (f *fetched[T]) begin(now time.Time) bool {
	if f.loading || now.Before(f.next) {
		return false
	}
	f.loading = true
	return true
}

// finish records a result. After an error the last good value stays.
func (f *fetched[T]) finish(val *T, err error, now time.Time, keep time.Duration) {
	f.loading, f.err = false, err
	if err != nil {
		f.next = now.Add(retryEvery)
		return
	}
	f.val, f.next = val, now.Add(keep)
}

type promptKind int

const (
	promptNone promptKind = iota
	promptSplitRight
	promptSplitDown
	promptReplace
)

type model struct {
	src      Source
	root     *Node
	focus    *Node
	zoomed   bool
	savePath string // empty for sessions that are not kept

	w, h    int
	weather map[string]*fetched[Forecast]
	maps    map[string]*fetched[RainMap]
	mapLog  [mapsPerMinute]time.Time // latest map requests, oldest first
	started time.Time
	last    time.Time

	offset time.Duration // time travel relative to now, shared by all panes
	lapse  bool

	prompt    promptKind
	input     []rune
	searching bool
	searchID  int // discards results of a cancelled search
	notice    string

	fahrenheit, calm, help bool
}

func newModel(src Source) *model {
	now := time.Now()
	return &model{src: src, weather: map[string]*fetched[Forecast]{}, maps: map[string]*fetched[RainMap]{}, started: now, last: now}
}

func tick() tea.Cmd {
	return tea.Tick(frameTime, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tea.Batch(tick(), m.fetchDue(time.Now())) }

// fetchDue starts a request for every place whose data is missing or stale,
// and for the rain map if the focused pane is large enough to show one.
func (m *model) fetchDue(now time.Time) tea.Cmd {
	var cmds []tea.Cmd
	for _, n := range m.root.leaves() {
		p := n.Place
		if entry(m.weather, p.key()).begin(now) {
			cmds = append(cmds, func() tea.Msg {
				f, err := m.src.Forecast(p)
				return forecastMsg{p.key(), f, err}
			})
		}
	}
	if r := m.rects(nil)[m.focus]; isLarge(r.W, r.H) && now.Sub(m.mapLog[0]) >= time.Minute {
		p := m.focus.Place
		if entry(m.maps, p.key()).begin(now) {
			copy(m.mapLog[:], m.mapLog[1:])
			m.mapLog[mapsPerMinute-1] = now
			cmds = append(cmds, func() tea.Msg {
				rain, err := m.src.RainMap(p)
				return rainMapMsg{p.key(), rain, err}
			})
		}
	}
	return tea.Batch(cmds...)
}

func (m *model) receive(msg forecastMsg, now time.Time) {
	entry(m.weather, msg.key).finish(msg.f, msg.err, now, refreshEvery)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		now := time.Time(msg)
		if m.lapse {
			m.offset += time.Duration(now.Sub(m.last).Seconds() * float64(lapseRate))
			if m.offset >= maxOffset {
				m.offset, m.lapse = maxOffset, false
			}
		}
		m.last = now
		return m, tea.Batch(tick(), m.fetchDue(now))
	case forecastMsg:
		m.receive(msg, time.Now())
	case rainMapMsg:
		entry(m.maps, msg.key).finish(msg.m, msg.err, time.Now(), mapEvery)
	case placeMsg:
		m.place(msg)
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.notice = ""
		if m.prompt != promptNone {
			return m, m.promptKey(msg)
		}
		if msg.Type != tea.KeyRunes {
			return m, m.key(msg.String())
		}
		// Keys pressed in quick succession arrive together. Stop at one that
		// opens a prompt, so that the rest are not taken as commands.
		for _, r := range msg.Runes {
			if cmd := m.key(string(r)); cmd != nil || m.prompt != promptNone {
				return m, cmd
			}
		}
	}
	return m, nil
}

func (m *model) key(k string) tea.Cmd {
	if m.help {
		m.help = false
		return nil
	}
	switch k {
	case "q":
		return tea.Quit
	case "?":
		m.help = true
	case "%", "|":
		m.startSplit(promptSplitRight)
	case `"`, "-":
		m.startSplit(promptSplitDown)
	case "e":
		m.prompt = promptReplace
	case "x":
		if m.root.leaf() {
			m.notice = "last pane; press q to quit"
			break
		}
		m.focus = m.root.remove(m.focus)
		m.zoomed = false
		m.save()
	case "z":
		m.zoomed = !m.zoomed && !m.root.leaf()
	case "tab", "o":
		m.cycle(1)
	case "shift+tab":
		m.cycle(-1)
	case "left", "h":
		m.move(-1, 0)
	case "right", "l":
		m.move(1, 0)
	case "up", "k":
		m.move(0, -1)
	case "down", "j":
		m.move(0, 1)
	case "[":
		m.travel(-time.Hour)
	case "]":
		m.travel(time.Hour)
	case "{":
		m.travel(-6 * time.Hour)
	case "}":
		m.travel(6 * time.Hour)
	case "0":
		m.offset, m.lapse = 0, false
	case "p", " ":
		m.lapse = !m.lapse
		if m.lapse && m.offset >= maxOffset {
			m.offset = 0
		}
	case "u":
		m.fahrenheit = !m.fahrenheit
	case "c":
		m.calm = !m.calm
		m.notice = "lightning and pulse on"
		if m.calm {
			m.notice = "lightning and pulse off"
		}
	case "r":
		for _, wx := range m.weather {
			wx.next = time.Time{}
		}
	}
	return nil
}

func (m *model) startSplit(kind promptKind) {
	m.zoomed = false
	r := m.rects(nil)[m.focus]
	if kind == promptSplitRight && r.W < 2*minPaneW+1 || kind == promptSplitDown && r.H < 2*minPaneH+1 {
		m.notice = "no room for another pane"
		return
	}
	m.prompt = kind
}

func (m *model) travel(d time.Duration) {
	m.lapse = false
	m.offset = max(minOffset, min(maxOffset, m.offset+d)).Round(time.Hour)
}

func (m *model) cycle(d int) {
	all := m.root.leaves()
	for i, n := range all {
		if n == m.focus {
			m.focus = all[(i+d+len(all))%len(all)]
			return
		}
	}
}

func (m *model) move(dx, dy int) {
	panes := map[*Node]Rect{}
	m.root.layout(m.area(), panes, func(Rect) {})
	m.focus = neighbor(panes, m.root.leaves(), m.focus, dx, dy)
}

func (m *model) promptKey(k tea.KeyMsg) tea.Cmd {
	switch k.Type {
	case tea.KeyEsc:
		m.closePrompt()
	case tea.KeyBackspace:
		if len(m.input) > 0 && !m.searching {
			m.input = m.input[:len(m.input)-1]
		}
	case tea.KeyEnter:
		query := strings.TrimSpace(string(m.input))
		if query == "" || m.searching {
			return nil
		}
		m.searching = true
		id := m.searchID
		return func() tea.Msg {
			p, err := m.src.Find(query)
			return placeMsg{id, p, err}
		}
	case tea.KeyRunes, tea.KeySpace:
		if !m.searching {
			m.input = append(m.input, k.Runes...)
		}
	}
	return nil
}

func (m *model) closePrompt() {
	m.prompt, m.input, m.searching = promptNone, nil, false
	m.searchID++
}

func (m *model) place(msg placeMsg) {
	if msg.id != m.searchID {
		return
	}
	if msg.err != nil {
		m.searching = false // leave the query open for editing
		m.notice = msg.err.Error()
		return
	}
	switch m.prompt {
	case promptReplace:
		m.focus.Place = msg.place
	case promptSplitRight, promptSplitDown:
		m.focus = m.focus.split(m.prompt == promptSplitRight, msg.place)
	}
	m.closePrompt()
	m.save()
}

func (m *model) save() {
	if m.savePath == "" {
		return
	}
	if err := saveSession(m.savePath, m.root); err != nil {
		m.notice = "session not saved: " + err.Error()
	}
}

func (m *model) area() Rect { return Rect{0, 0, m.w, max(0, m.h-1)} }

// rects lays out the visible panes, honoring zoom.
func (m *model) rects(divider func(Rect)) map[*Node]Rect {
	if divider == nil {
		divider = func(Rect) {}
	}
	panes := map[*Node]Rect{}
	if m.zoomed {
		panes[m.focus] = m.area()
	} else {
		m.root.layout(m.area(), panes, divider)
	}
	return panes
}

func (m *model) View() string {
	if m.w < 1 || m.h < 2 {
		return ""
	}
	c := newCanvas(m.w, m.h)
	border := map[[2]int]bool{}
	panes := m.rects(func(d Rect) {
		for y := d.Y; y < d.Y+d.H; y++ {
			for x := d.X; x < d.X+d.W; x++ {
				border[[2]int{x, y}] = true
			}
		}
	})
	now := time.Now()
	for n, r := range panes {
		if r.W > 0 && r.H > 0 {
			c.blit(m.drawPane(n.Place, r, now), r.X, r.Y)
		}
	}
	m.drawBorders(c, border, panes[m.focus])
	if m.help {
		m.drawHelp(c)
	}
	m.drawStatus(c, now)
	return c.String()
}

func (m *model) drawPane(p Place, r Rect, now time.Time) *Canvas {
	wx := m.weather[p.key()]
	if wx == nil || wx.val == nil {
		c := newCanvas(r.W, r.H)
		for i := range c.px {
			c.px[i] = hex(0x10131c)
		}
		c.print(1, 0, " "+p.Name, white, true, 0)
		text := " looking out the window..."
		if wx != nil && wx.err != nil {
			text = " no signal: " + wx.err.Error()
		}
		c.print(1, 1, text, dim, false, 0)
		return c
	}
	s := Scene{
		Place: p, Forecast: wx.val, Cond: wx.val.Now,
		When: now.Add(m.offset), Clock: now.Sub(m.started).Seconds(),
		Fahrenheit: m.fahrenheit, Calm: m.calm,
	}
	if m.offset != 0 {
		s.Cond = wx.val.At(s.When)
	}
	c := newCanvas(r.W, r.H)
	sceneW := r.W
	if isLarge(r.W, r.H) {
		sceneW -= panelW
		rain, status := m.rainFor(p)
		c.blit(s.drawPanel(r.H, rain, status), sceneW, 0)
	}
	c.blit(s.draw(sceneW, r.H), 0, 0)
	if wx.err != nil && sceneW > 10 {
		c.print(sceneW-8, 0, " stale ", hex(0xffb454), false, 0.5)
	}
	return c
}

// rainFor returns the map for p, or a reason there is none.
func (m *model) rainFor(p Place) (*RainMap, string) {
	f := m.maps[p.key()]
	switch {
	case f == nil && p == m.focus.Place:
		return nil, "map queued, up to a minute..."
	case f == nil:
		return nil, "focus this pane to load the map"
	case f.val == nil && f.err != nil:
		return nil, "no map: " + f.err.Error()
	}
	return f.val, "loading the map..."
}

func (m *model) drawBorders(c *Canvas, border map[[2]int]bool, f Rect) {
	// Indexed by which neighbors are borders: up=1, down=2, right=4, left=8.
	glyphs := []rune("││││─└┌├─┘┐┤─┴┬┼")
	for at := range border {
		x, y := at[0], at[1]
		mask := 0
		for i, d := range [][2]int{{0, -1}, {0, 1}, {1, 0}, {-1, 0}} {
			if border[[2]int{x + d[0], y + d[1]}] {
				mask |= 1 << i
			}
		}
		col := hex(0x4a5266)
		if x >= f.X-1 && x <= f.X+f.W && y >= f.Y-1 && y <= f.Y+f.H {
			col = hex(0x5cc8ff)
		}
		c.fillCell(x, y, hex(0x0b0d14))
		c.print(x, y, string(glyphs[mask]), col, false, 0)
	}
}

func (m *model) drawStatus(c *Canvas, now time.Time) {
	bg, ink := hex(0x0b57ad), white
	y := m.h - 1
	for x := range m.w {
		c.fillCell(x, y, bg)
	}
	if m.prompt != promptNone {
		label := map[promptKind]string{
			promptSplitRight: "split right, city: ",
			promptSplitDown:  "split down, city: ",
			promptReplace:    "change city to: ",
		}[m.prompt]
		tail := "█  (enter: go, esc: cancel)"
		if m.searching {
			tail = "  searching..."
		} else if m.notice != "" {
			tail = "█  " + m.notice
		}
		c.print(1, y, label+string(m.input)+tail, ink, true, 0)
		return
	}

	right := now.Format("15:04")
	if m.offset != 0 {
		right = fmt.Sprintf("%+.0fh  ", math.Round(m.offset.Hours())) + right
	}
	if m.lapse {
		right = "▶ " + right
	}
	right += "  ? help "
	end := m.w - len([]rune(right))
	c.print(end, y, right, ink, true, 0)

	x := c.print(0, y, " [skymux] ", ink, true, 0)
	if m.notice != "" {
		c.print(x, y, m.notice, ink, true, 0)
		return
	}
	for i, n := range m.root.leaves() {
		name := fmt.Sprintf("%d:%s", i, n.Place.Name)
		if n == m.focus {
			name += "*"
			if m.zoomed {
				name += "Z"
			}
		}
		if x+len([]rune(name))+1 >= end {
			break
		}
		x = c.print(x, y, name+" ", ink, n == m.focus, 0)
	}
}

func (m *model) drawHelp(c *Canvas) {
	lines := []string{
		"skymux: a multiplexer for weather",
		"",
		"%  |      split right",
		`"  -      split down`,
		"e         change this pane's city",
		"x         close pane",
		"z         zoom pane",
		"arrows    move focus (also hjkl, tab)",
		"",
		"[  ]      back / forward 1 hour",
		"{  }      back / forward 6 hours",
		"p         play time-lapse",
		"0         return to now",
		"",
		"u         switch units",
		"c         lightning and pulse on / off",
		"r         refresh",
		"q         quit",
	}
	const width = 42
	x0, y0 := max(0, (c.W-width)/2), max(0, (c.H-1-len(lines)-2)/2)
	for i := -1; i <= len(lines); i++ {
		text := ""
		if i >= 0 && i < len(lines) {
			text = lines[i]
		}
		y := y0 + i + 1
		if y >= c.H-1 {
			break
		}
		for x := x0; x < min(c.W, x0+width); x++ {
			c.fillCell(x, y, hex(0x141926))
		}
		c.print(x0, y, fmt.Sprintf("  %-*s", width-2, text), white, i == 0, 0)
	}
}
