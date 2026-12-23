package main

import (
	"math"
	"time"
)

// Low-precision solar and lunar positions, good to about a degree, using the
// standard formulas from Meeus, "Astronomical Algorithms".

const (
	rad       = math.Pi / 180
	obliquity = 23.4397 * rad
)

// Body is a position in the local sky, in degrees. Azimuth is clockwise from
// north.
type Body struct{ Elev, Az float64 }

func daysJ2000(t time.Time) float64 { return float64(t.Unix())/86400 - 10957.5 }

func sunLongitude(d float64) float64 {
	m := rad * (357.5291 + 0.98560028*d)
	c := rad * (1.9148*math.Sin(m) + 0.02*math.Sin(2*m) + 0.0003*math.Sin(3*m))
	return m + c + rad*102.9372 + math.Pi
}

func moonLongitude(d float64) float64 {
	return rad*(218.316+13.176396*d) + rad*6.289*math.Sin(rad*(134.963+13.064993*d))
}

func fromEcliptic(lon, beta, d, latDeg, lonDeg float64) Body {
	ra := math.Atan2(math.Sin(lon)*math.Cos(obliquity)-math.Tan(beta)*math.Sin(obliquity), math.Cos(lon))
	dec := math.Asin(math.Sin(beta)*math.Cos(obliquity) + math.Cos(beta)*math.Sin(obliquity)*math.Sin(lon))
	hour := rad*(280.16+360.9856235*d) + lonDeg*rad - ra
	lat := latDeg * rad
	elev := math.Asin(math.Sin(lat)*math.Sin(dec) + math.Cos(lat)*math.Cos(dec)*math.Cos(hour))
	az := math.Atan2(math.Sin(hour), math.Cos(hour)*math.Sin(lat)-math.Tan(dec)*math.Cos(lat)) + math.Pi
	return Body{elev / rad, math.Mod(az/rad+360, 360)}
}

func sunAt(t time.Time, lat, lon float64) Body {
	d := daysJ2000(t)
	return fromEcliptic(sunLongitude(d), 0, d, lat, lon)
}

func moonAt(t time.Time, lat, lon float64) Body {
	d := daysJ2000(t)
	beta := rad * 5.128 * math.Sin(rad*(93.272+13.229350*d))
	return fromEcliptic(moonLongitude(d), beta, d, lat, lon)
}

// moonPhase runs 0 (new) through 0.5 (full) and back to 1.
func moonPhase(t time.Time) float64 {
	d := daysJ2000(t)
	p := (moonLongitude(d) - sunLongitude(d)) / (2 * math.Pi)
	return p - math.Floor(p)
}
