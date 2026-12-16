// Package clock gives the app one notion of "now" and "today" in the server time zone,
// and lets tests move time.
package clock

import "time"

const DateLayout = "2006-01-02"

type Clock struct {
	Loc *time.Location
	// Now is replaceable in tests.
	Now func() time.Time
}

func New(loc *time.Location) *Clock {
	return &Clock{Loc: loc, Now: time.Now}
}

// Today returns today's date (YYYY-MM-DD) in the server time zone.
func (c *Clock) Today() string { return c.Now().In(c.Loc).Format(DateLayout) }

// DateOf converts an instant to a local date string.
func (c *Clock) DateOf(t time.Time) string { return t.In(c.Loc).Format(DateLayout) }

// ParseDate validates a YYYY-MM-DD string.
func ParseDate(s string) (time.Time, error) { return time.Parse(DateLayout, s) }

// AddDays adds n calendar days to a YYYY-MM-DD date.
func AddDays(date string, n int) string {
	t, err := ParseDate(date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format(DateLayout)
}
