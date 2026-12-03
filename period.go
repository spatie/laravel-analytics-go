package analytics

import (
	"errors"
	"time"

	data "google.golang.org/api/analyticsdata/v1beta"
)

// Period includes both dates in the GA4 property's timezone.
type Period struct {
	StartDate time.Time
	EndDate   time.Time
}

// Create rejects a start after the end. DateRange omits the times of day.
func Create(start, end time.Time) (Period, error) {
	if start.After(end) {
		return Period{}, errors.New("analytics: start date cannot be after end date")
	}
	return Period{StartDate: start, EndDate: end}, nil
}

// Days includes today and the preceding n days. Pass today in the property's timezone.
func Days(n int, today time.Time) (Period, error) {
	if n < 0 || n > 3652058 {
		return Period{}, errors.New("analytics: days outside supported calendar")
	}
	today = midnight(today)
	return checkedPeriod(today.AddDate(0, 0, -n), today)
}

// Months includes today and the preceding n months, clamping to the last valid day.
func Months(n int, today time.Time) (Period, error) {
	if n < 0 || n > 119987 {
		return Period{}, errors.New("analytics: months outside supported calendar")
	}
	today = midnight(today)
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()).AddDate(0, -n, 0)
	day := min(today.Day(), first.AddDate(0, 1, -1).Day())
	return checkedPeriod(first.AddDate(0, 0, day-1), today)
}

// Years clamps February 29 to February 28 in non-leap years.
func Years(n int, today time.Time) (Period, error) {
	if n < 0 || n > 9998 {
		return Period{}, errors.New("analytics: years outside supported calendar")
	}
	return Months(n*12, today)
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func checkedPeriod(start, end time.Time) (Period, error) {
	if start.Year() < 1 || end.Year() > 9999 {
		return Period{}, errors.New("analytics: period outside years 1 through 9999")
	}
	return Create(start, end)
}

// DateRange converts a period to the official Google API type.
func (p Period) DateRange() *data.DateRange {
	return &data.DateRange{StartDate: p.StartDate.Format("2006-01-02"), EndDate: p.EndDate.Format("2006-01-02")}
}

// MinuteRange selects inclusive minutes ago for realtime reports.
type MinuteRange struct {
	StartMinutesAgo int64
	EndMinutesAgo   int64
}

func (m MinuteRange) validate() error {
	if m.EndMinutesAgo < 0 || m.StartMinutesAgo < m.EndMinutesAgo || m.StartMinutesAgo > 29 {
		return errors.New("analytics: realtime minutes must satisfy 0 <= end <= start <= 29")
	}
	return nil
}
