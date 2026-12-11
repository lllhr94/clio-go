package timeline

import (
	"testing"
	"time"
)

func parseTime(t *testing.T, value string) time.Time {
	t.Helper()
	stamp, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return stamp
}

func TestRelative(t *testing.T) {
	const now = "2026-12-11T10:50:00Z"
	for _, tc := range []struct {
		name, zone, now, at, label, group string
	}{
		{"just now", "Asia/Shanghai", now, "2026-12-11T10:49:01Z", "刚刚", "today"},
		{"minutes", "Asia/Shanghai", now, "2026-12-11T10:27:00Z", "23 分钟前", "today"},
		{"one hour", "Asia/Shanghai", now, "2026-12-11T09:50:00Z", "17:50", "today"},
		{"yesterday", "Asia/Shanghai", now, "2026-12-10T10:00:00Z", "昨天", "yesterday"},
		{"this week", "Asia/Shanghai", now, "2026-12-08T10:00:00Z", "周二", "week"},
		{"last week", "Asia/Shanghai", now, "2026-12-06T10:00:00Z", "上周", "last-week"},
		{"last month", "Asia/Shanghai", now, "2026-11-25T10:00:00Z", "上个月", "last-month"},
		{"earlier", "Asia/Shanghai", now, "2025-03-12T10:00:00Z", "2025年3月", "earlier"},
		{"unknown", "Asia/Shanghai", now, "", "时间未知", "earlier"},
		{"yesterday within the hour", "UTC", "2027-01-01T00:05:00Z", "2026-12-31T23:59:00Z", "6 分钟前", "yesterday"},
		{"same instant in Shanghai", "Asia/Shanghai", "2027-01-01T12:00:00Z", "2026-12-31T23:59:00Z", "07:59", "today"},
		{"same instant in UTC", "UTC", "2027-01-01T12:00:00Z", "2026-12-31T23:59:00Z", "昨天", "yesterday"},
		{"prior month and year", "UTC", "2027-01-11T12:00:00Z", "2026-12-31T23:59:00Z", "上个月", "last-month"},
		{"DST fall back", "America/New_York", "2026-11-02T05:10:00Z", "2026-11-02T04:50:00Z", "20 分钟前", "yesterday"},
		{"DST spring forward", "America/New_York", "2026-03-09T04:05:00Z", "2026-03-08T04:59:00Z", "上周", "last-week"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			localNow := parseTime(t, tc.now).In(Location(tc.zone))
			var at *int64
			if tc.at != "" {
				at = new(parseTime(t, tc.at).UnixMilli())
			}
			if label, group := Relative(at, localNow); label != tc.label || group != tc.group {
				t.Fatalf("Relative = %q, %q; want %q, %q", label, group, tc.label, tc.group)
			}
		})
	}
}

func TestPromptPrefix(t *testing.T) {
	at := new(parseTime(t, "2026-12-11T10:50:00Z").UnixMilli())
	loc := Location("Asia/Shanghai")
	for _, tc := range []struct {
		name         string
		at, previous *int64
		want         string
	}{
		{"unknown", nil, at, "[时间未知] "},
		{"no predecessor", at, nil, "[2026-12-11 周五 18:50] "},
		{"short gap", at, new(*at - time.Hour.Milliseconds() + 1), "[2026-12-11 周五 18:50] "},
		{"one hour", at, new(*at - time.Hour.Milliseconds()), "[2026-12-11 周五 18:50 · 距上条已过 1 小时] "},
		{"three days", at, new(*at - (76 * time.Hour).Milliseconds()), "[2026-12-11 周五 18:50 · 距上条已过 3 天] "},
		{"epoch is known", new(int64(0)), nil, "[1970-01-01 周四 08:00] "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PromptPrefix(tc.at, tc.previous, loc); got != tc.want {
				t.Fatalf("PromptPrefix = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestLocationFallback(t *testing.T) {
	if got := Location("America/New_York"); got.String() != "America/New_York" {
		t.Fatalf("IANA time zone = %s", got)
	}
	for _, name := range []string{"", "Invalid/Timezone"} {
		if got := Location(name); got != time.Local {
			t.Fatalf("Location(%q) = %s; want node local %s", name, got, time.Local)
		}
	}
}

func TestName(t *testing.T) {
	at := parseTime(t, "2026-12-11T10:50:00Z")
	for _, tc := range []struct {
		loc  *time.Location
		want string
	}{
		{Location("Asia/Shanghai"), "Asia/Shanghai"},
		{time.UTC, "UTC"},
		{time.FixedZone("Local", 8*3600), "UTC+08:00"},
		{time.FixedZone("Local", -(9*3600 + 30*60)), "UTC-09:30"},
	} {
		if got := Name(tc.loc, at); got != tc.want {
			t.Fatalf("Name(%s) = %q; want %q", tc.loc, got, tc.want)
		}
	}
}
