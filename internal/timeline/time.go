// Package timeline formats the timestamps shared by clients and nodes.
package timeline

import (
	"fmt"
	"time"
	_ "time/tzdata" // keep IANA zones available on devices without a zoneinfo database
)

// Location resolves a client-supplied IANA time zone, falling back to the node's
// local zone (which Go initializes to UTC if no local zone is available).
func Location(name string) *time.Location {
	if name != "" && name != "Local" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	if time.Local != nil {
		return time.Local
	}
	return time.UTC
}

// Name labels loc for the model. The node's fallback zone is called "Local",
// which tells the model nothing, so it is shown as its UTC offset at instead.
func Name(loc *time.Location, at time.Time) string {
	if name := loc.String(); name != "" && name != "Local" {
		return name
	}
	_, offset := at.In(loc).Zone()
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	return fmt.Sprintf("UTC%c%02d:%02d", sign, offset/3600, offset%3600/60)
}

var weekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// PromptPrefix uses only this message and its immediate predecessor, so later
// turns cannot change the elapsed time it reports.
func PromptPrefix(at, previous *int64, loc *time.Location) string {
	if at == nil {
		return "[时间未知] "
	}
	stamp := time.UnixMilli(*at).In(loc)
	prefix := stamp.Format("2006-01-02") + " " + weekdays[stamp.Weekday()] + " " + stamp.Format("15:04")
	if previous != nil {
		gap := stamp.Sub(time.UnixMilli(*previous))
		switch {
		case gap >= 24*time.Hour:
			prefix += fmt.Sprintf(" · 距上条已过 %d 天", gap/(24*time.Hour))
		case gap >= time.Hour:
			prefix += fmt.Sprintf(" · 距上条已过 %d 小时", gap/time.Hour)
		}
	}
	return "[" + prefix + "] "
}

// Relative returns the label and sidebar group for a timestamp in now's zone.
// Labels under an hour use elapsed time, while groups use calendar boundaries.
func Relative(at *int64, now time.Time) (label, group string) {
	if at == nil {
		return "时间未知", "earlier"
	}
	stamp := time.UnixMilli(*at).In(now.Location())
	if stamp.After(now) {
		stamp = now
	}
	label, group = calendarLabel(stamp, now)
	switch elapsed := now.Sub(stamp); {
	case elapsed < time.Minute:
		label = "刚刚"
	case elapsed < time.Hour:
		label = fmt.Sprintf("%d 分钟前", elapsed/time.Minute)
	}
	return label, group
}

func calendarLabel(stamp, now time.Time) (string, string) {
	// Compare local calendar dates in UTC so DST cannot shift the boundaries.
	day, today := calendarDate(stamp), calendarDate(now)
	daysSinceMonday := (int(today.Weekday()) + 6) % 7
	monday := today.AddDate(0, 0, -daysSinceMonday)
	switch {
	case day.Equal(today):
		return stamp.Format("15:04"), "today"
	case day.Equal(today.AddDate(0, 0, -1)):
		return "昨天", "yesterday"
	case !day.Before(monday):
		return weekdays[stamp.Weekday()], "week"
	case !day.Before(monday.AddDate(0, 0, -7)):
		return "上周", "last-week"
	default:
		lastMonth := time.Date(today.Year(), today.Month()-1, 1, 0, 0, 0, 0, time.UTC)
		if day.Year() == lastMonth.Year() && day.Month() == lastMonth.Month() {
			return "上个月", "last-month"
		}
		return stamp.Format("2006年1月"), "earlier"
	}
}

func calendarDate(stamp time.Time) time.Time {
	y, m, d := stamp.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
