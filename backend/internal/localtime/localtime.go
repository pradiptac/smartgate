// Package localtime writes times as the clocks at a location show them.
package localtime

import (
	"cmp"
	"fmt"
	"time"
)

const (
	dateFormat = "Monday 2 January 2006"
	timeFormat = "15:04"
)

// Span is from when to when. A visit within one day names the day once.
func Span(from, to time.Time, zone string) string {
	start, end := in(from, zone), in(to, zone)
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return fmt.Sprintf("%s, %s to %s", start.Format(dateFormat), start.Format(timeFormat), end.Format(timeFormat))
	}
	return fmt.Sprintf("%s to %s", Moment(from, zone), Moment(to, zone))
}

// Moment is a day and a time.
func Moment(t time.Time, zone string) string {
	return in(t, zone).Format(dateFormat + ", " + timeFormat)
}

// Short is a day and a time for a small card.
func Short(t time.Time, zone string) string {
	return in(t, zone).Format("2 Jan 2006, " + timeFormat)
}

func in(t time.Time, zone string) time.Time {
	at, err := time.LoadLocation(cmp.Or(zone, "UTC"))
	if err != nil {
		return t.UTC()
	}
	return t.In(at)
}
