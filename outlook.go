package main

import (
	"fmt"
	"strings"
	"time"
)

type Level int

const (
	Calm Level = iota
	Change
	Severe
)

const (
	outlookHours = 12
	freezeHours  = 24   // a freeze takes longer to prepare for
	severeGust   = 80.0 // km/h
	coldSnap     = 8.0  // degrees C colder than the same hour a day earlier
	coldDrop     = 4.0  // and at least this much colder than now
)

// Outlook is the one thing worth knowing about the next few hours.
type Outlook struct {
	Level    Level
	Headline string
	In       time.Duration // time until the event, zero when under way
}

// outlook scans the hours after from. cur is the weather at from. A severe
// event beats a change for the worse, which beats an improvement; within a kind
// the soonest event wins. An improvement needs no warning, so it stays calm.
func outlook(f *Forecast, cur Conditions, from time.Time) Outlook {
	at := func(h int) Conditions {
		if h == 0 {
			return cur
		}
		return f.At(from.Add(time.Duration(h) * time.Hour))
	}
	for h := range outlookHours + 1 {
		if what := severe(at(h)); what != "" {
			return event(Severe, what, h)
		}
	}
	for h := 1; h <= outlookHours; h++ {
		if what := change(cur, at(h)); what != "" {
			return event(Change, what, h)
		}
		if cur.Temp-at(h).Temp >= coldDrop && snap(f, at(h), from, h) && !snap(f, cur, from, 0) {
			return event(Change, "much colder", h)
		}
	}
	for h := outlookHours + 1; h <= freezeHours; h++ {
		if cur.Temp > 0 && at(h).Temp <= 0 {
			return event(Change, "freezing", h)
		}
	}
	for h := 1; h <= outlookHours; h++ {
		if what := improvement(cur, at(h)); what != "" {
			return event(Calm, what, h)
		}
	}
	if p := skyFor(cur.Code).Precip; p != Dry {
		return Outlook{Headline: fmt.Sprintf("%s for %dh+", p, outlookHours)}
	}
	return Outlook{Headline: fmt.Sprintf("steady for %dh", outlookHours)}
}

func event(l Level, what string, h int) Outlook {
	when := "now"
	if h > 0 {
		when = fmt.Sprintf("in %dh", h)
	}
	return Outlook{l, what + " " + when, time.Duration(h) * time.Hour}
}

func severe(c Conditions) string {
	switch c.Code {
	case 56, 57, 65, 66, 67, 75, 82, 95, 96, 99:
		return strings.ToLower(skyFor(c.Code).Label)
	}
	if c.Gust >= severeGust {
		return "damaging wind"
	}
	return ""
}

func change(cur, next Conditions) string {
	was, will := skyFor(cur.Code).Precip, skyFor(next.Code).Precip
	switch {
	case was == Dry && will != Dry:
		return will.String()
	case will != Dry && was != will:
		return "turning to " + will.String()
	case cur.Temp > 0 && next.Temp <= 0:
		return "freezing"
	}
	return ""
}

func improvement(cur, next Conditions) string {
	was, will := skyFor(cur.Code).Precip, skyFor(next.Code).Precip
	switch {
	case was != Dry && will == Dry:
		return was.String() + " stops"
	case cur.Temp <= 0 && next.Temp > 0:
		return "thaw"
	}
	return ""
}

// snap reports whether c, h hours after from, is far colder than a day before.
// Comparing with the same hour ignores the ordinary cooling of an evening.
func snap(f *Forecast, c Conditions, from time.Time, h int) bool {
	before := from.Add(time.Duration(h-24) * time.Hour)
	return !before.Before(f.Start) && f.At(before).Temp-c.Temp >= coldSnap
}

func (p Precip) String() string { return [...]string{"dry", "rain", "snow"}[p] }
