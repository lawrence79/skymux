// Command coast rebuilds coast.bin.gz, the map outlines embedded in skymux, from
// Natural Earth 1:50m vectors (public domain). Run it from the repository root:
//
//	go run ./tools/coast
//
// The output is gzipped varints: for each line, its kind, its point count, then
// zigzag deltas of longitude and latitude in hundredths of a degree.
package main

import (
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
)

const (
	base      = "https://raw.githubusercontent.com/nvkelso/natural-earth-vector/v5.1.2/geojson/"
	tolerance = 0.03 // degrees, well under one map pixel
)

type point [2]float64

func main() {
	out, err := os.Create("coast.bin.gz")
	if err != nil {
		log.Fatal(err)
	}
	zw, _ := gzip.NewWriterLevel(out, gzip.BestCompression)
	for kind, name := range []string{
		"ne_50m_coastline",
		"ne_50m_admin_0_boundary_lines_land",
		"ne_50m_admin_1_states_provinces_lines",
	} {
		lines, err := load(name)
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		for _, l := range lines {
			l = simplify(l)
			buf := binary.AppendUvarint(nil, uint64(kind))
			buf = binary.AppendUvarint(buf, uint64(len(l)))
			var px, py int64
			for _, p := range l {
				x, y := int64(math.Round(p[0]*100)), int64(math.Round(p[1]*100))
				buf = binary.AppendVarint(buf, x-px)
				buf = binary.AppendVarint(buf, y-py)
				px, py = x, y
			}
			if _, err := zw.Write(buf); err != nil {
				log.Fatal(err)
			}
		}
		fmt.Println(name, len(lines), "lines")
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}

func load(name string) ([][]point, error) {
	resp, err := http.Get(base + name + ".geojson")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	var doc struct {
		Features []struct {
			Geometry struct {
				Type        string
				Coordinates json.RawMessage
			}
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	var lines [][]point
	for _, f := range doc.Features {
		switch f.Geometry.Type {
		case "LineString":
			var l []point
			if err := json.Unmarshal(f.Geometry.Coordinates, &l); err != nil {
				return nil, err
			}
			lines = append(lines, l)
		case "MultiLineString":
			var ls [][]point
			if err := json.Unmarshal(f.Geometry.Coordinates, &ls); err != nil {
				return nil, err
			}
			lines = append(lines, ls...)
		}
	}
	return lines, nil
}

// simplify is Douglas-Peucker.
func simplify(l []point) []point {
	if len(l) < 3 {
		return l
	}
	a, b := l[0], l[len(l)-1]
	dx, dy := b[0]-a[0], b[1]-a[1]
	length := math.Hypot(dx, dy)
	worst, at := 0.0, 0
	for i, p := range l[1 : len(l)-1] {
		d := math.Hypot(p[0]-a[0], p[1]-a[1])
		if length > 0 {
			d = math.Abs(dx*(p[1]-a[1])-dy*(p[0]-a[0])) / length
		}
		if d > worst {
			worst, at = d, i+1
		}
	}
	if worst <= tolerance {
		return []point{a, b}
	}
	left := simplify(l[:at+1])
	return append(left[:len(left):len(left)], simplify(l[at:])[1:]...)
}
