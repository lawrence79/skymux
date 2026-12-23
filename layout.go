package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	minPaneW = 14
	minPaneH = 4
)

type Rect struct{ X, Y, W, H int }

// Node is a binary split tree. A leaf shows Place; an inner node splits its
// area between A and B, side by side when Vertical is set.
type Node struct {
	Place    Place `json:"place,omitempty"`
	Vertical bool  `json:"vertical,omitempty"`
	A        *Node `json:"a,omitempty"`
	B        *Node `json:"b,omitempty"`
}

func (n *Node) leaf() bool { return n.A == nil }

func (n *Node) leaves() []*Node {
	if n.leaf() {
		return []*Node{n}
	}
	return append(n.A.leaves(), n.B.leaves()...)
}

// layout assigns a rectangle to every leaf and reports each divider.
func (n *Node) layout(r Rect, panes map[*Node]Rect, divider func(Rect)) {
	if n.leaf() {
		panes[n] = r
		return
	}
	a, b, d := r, r, r
	if n.Vertical {
		a.W = max(0, (r.W-1)/2)
		d.X, d.W = r.X+a.W, min(1, r.W)
		b.X, b.W = d.X+1, max(0, r.W-a.W-1)
	} else {
		a.H = max(0, (r.H-1)/2)
		d.Y, d.H = r.Y+a.H, min(1, r.H)
		b.Y, b.H = d.Y+1, max(0, r.H-a.H-1)
	}
	divider(d)
	n.A.layout(a, panes, divider)
	n.B.layout(b, panes, divider)
}

// split turns a leaf into a split and returns the new leaf.
func (n *Node) split(vertical bool, p Place) *Node {
	n.A, n.B = &Node{Place: n.Place}, &Node{Place: p}
	n.Place, n.Vertical = Place{}, vertical
	return n.B
}

// remove closes target, giving its space to its sibling. It returns the leaf
// that should take focus, or nil if target is not below n.
func (n *Node) remove(target *Node) *Node {
	if n.leaf() {
		return nil
	}
	if n.A == target || n.B == target {
		keep := n.A
		if keep == target {
			keep = n.B
		}
		*n = *keep
		return n.leaves()[0]
	}
	if f := n.A.remove(target); f != nil {
		return f
	}
	return n.B.remove(target)
}

func tile(places []Place, vertical bool) *Node {
	if len(places) == 1 {
		return &Node{Place: places[0]}
	}
	mid := (len(places) + 1) / 2
	return &Node{
		Vertical: vertical,
		A:        tile(places[:mid], !vertical),
		B:        tile(places[mid:], !vertical),
	}
}

// neighbor finds the closest pane in direction (dx, dy).
func neighbor(panes map[*Node]Rect, order []*Node, from *Node, dx, dy int) *Node {
	f := panes[from]
	best, bestScore := from, 1<<30
	for _, n := range order {
		r := panes[n]
		if n == from {
			continue
		}
		var gap, off int
		if dx != 0 {
			gap = r.X - (f.X + f.W)
			if dx < 0 {
				gap = f.X - (r.X + r.W)
			}
			off = abs((2*r.Y + r.H) - (2*f.Y + f.H))
		} else {
			gap = r.Y - (f.Y + f.H)
			if dy < 0 {
				gap = f.Y - (r.Y + r.H)
			}
			off = abs((2*r.X + r.W) - (2*f.X + f.W))
		}
		if gap < 0 {
			continue
		}
		if score := gap*1000 + off; score < bestScore {
			best, bestScore = n, score
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "skymux", "session.json"), nil
}

// loadSession returns nil when no session has been saved yet.
func loadSession(path string) (*Node, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var n Node
	if err := json.Unmarshal(b, &n); err != nil {
		return nil, err
	}
	if !n.valid() {
		return nil, errors.New("malformed layout; delete the file to start over")
	}
	return &n, nil
}

func (n *Node) valid() bool {
	if n.A == nil && n.B == nil {
		return n.Place.Name != ""
	}
	return n.A != nil && n.B != nil && n.A.valid() && n.B.valid()
}

func saveSession(path string, n *Node) error {
	b, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
