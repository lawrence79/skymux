package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"sync"
)

//go:embed coast.bin.gz
var coastData []byte

// outline is a coastline or border in degrees, with its bounding box.
type outline struct {
	border                 bool
	pts                    [][2]float64
	west, east, south, nor float64
}

var outlines = sync.OnceValue(func() []outline {
	zr, err := gzip.NewReader(bytes.NewReader(coastData))
	if err != nil {
		panic("corrupt embedded map: " + err.Error())
	}
	r := bufio.NewReader(zr)
	var all []outline
	for {
		kind, err := binary.ReadUvarint(r)
		if err != nil {
			return all // end of data
		}
		n, _ := binary.ReadUvarint(r)
		o := outline{border: kind > 0, west: 999, east: -999, south: 999, nor: -999}
		var x, y int64
		for range n {
			dx, _ := binary.ReadVarint(r)
			dy, _ := binary.ReadVarint(r)
			x, y = x+dx, y+dy
			lon, lat := float64(x)/100, float64(y)/100
			o.pts = append(o.pts, [2]float64{lon, lat})
			o.west, o.east = min(o.west, lon), max(o.east, lon)
			o.south, o.nor = min(o.south, lat), max(o.nor, lat)
		}
		all = append(all, o)
	}
})
