package trips

import (
	"slices"
	"time"
)

// IssuerClock is the card issuer's time zone, in which it dates and times its charges.
var IssuerClock = mustZone("America/New_York")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

const (
	untimedHours = 10 // a charge whose record gives no time was made in this many first hours of its date
	smallHours   = 6  // an in-person charge its record puts before this hour at home was stamped on another clock
)

// Span is the time from one moment through another.
type Span struct{ From, To time.Time }

// within reports whether all of s is in o.
func (s Span) within(o Span) bool { return !s.From.Before(o.From) && !s.To.After(o.To) }

// apart reports whether none of s is in o.
func (s Span) apart(o Span) bool { return s.To.Before(o.From) || s.From.After(o.To) }

// midnight is the start of date d in loc.
func midnight(d time.Time, loc *time.Location) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
}

// Made is when t was made: the moment its receipt gives, else the moment its card record
// gives, else its ledger date by the issuer's clock, whole, or its first hours when the record
// gives no time. A record authorized on another date, an everywhere merchant's, and an
// in-person one in the small hours at home say nothing about the time.
func (t Transaction) Made(s Settings) Span {
	if !t.Receipt.IsZero() {
		return Span{t.Receipt, t.Receipt}
	}
	start := midnight(t.Date, IssuerClock)
	whole := Span{start, midnight(t.Date.AddDate(0, 0, 1), IssuerClock)}
	d := t.Details
	switch {
	case everywhere(t, s.Everywhere) || !d.Authorized.Equal(t.Date):
		return whole
	case d.Made.IsZero():
		return Span{start, start.Add(untimedHours * time.Hour)}
	case d.InStore && d.Made.In(s.Home.Zone).Hour() < smallHours:
		return whole
	}
	return Span{d.Made, d.Made}
}

// Away is when t is away from home, from leaving to returning: from the departure of the
// calendar's flight leaving home on its first day to the arrival of the one returning on its
// last, else from the start of its first day and to the end of its last, at home.
func (t Trip) Away(calendar []Event, h Home) Span {
	var left, returned []time.Time
	for _, e := range calendar {
		if e.AllDay {
			continue
		}
		for _, ev := range e.Evidence(h) {
			switch {
			case ev.Sign == FlightOut && ev.Day.Equal(t.From):
				left = append(left, e.From)
			case ev.Sign == FlightBack && ev.Day.Equal(t.To):
				returned = append(returned, e.To)
			}
		}
	}
	s := Span{midnight(t.From, h.Zone), midnight(t.To.AddDate(0, 0, 1), h.Zone)}
	if len(left) > 0 {
		s.From = slices.MinFunc(left, time.Time.Compare)
	}
	if len(returned) > 0 {
		s.To = slices.MaxFunc(returned, time.Time.Compare)
	}
	return s
}
