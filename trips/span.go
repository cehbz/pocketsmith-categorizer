package trips

import "time"

// Span is the time from one moment through another.
type Span struct{ From, To time.Time }

// Made is when t was made.
func (t Transaction) Made(s Settings) Span { return Span{From: t.Date, To: t.Date} }

// Away is when t is away from home, from leaving to returning.
func (t Trip) Away(calendar []Event, h Home) Span { return Span{From: t.From, To: t.To} }
