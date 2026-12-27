package analytics

import (
	"strings"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	india, _ := time.LoadLocation("Asia/Kolkata")
	now := time.Date(2026, 12, 27, 15, 42, 0, 0, india)
	count := func(from, to time.Time, g Granularity) int {
		n := 0
		for t := from; t.Before(to); t = step(t, g) {
			n++
		}
		return n
	}
	for _, tt := range []struct {
		iv    Interval
		first time.Time
		start string
		g     Granularity
		n     int
	}{
		{Last24Hours, time.Time{}, "2026-12-26 16:00:00", Hour, 24}, // local hours, not :30
		{Last7Days, time.Time{}, "2026-12-21 00:00:00", Day, 7},
		{Last30Days, time.Time{}, "2026-11-28 00:00:00", Day, 30},
		{LastYear, time.Time{}, "2026-01-01 00:00:00", Month, 12},
		{AllTime, time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC), "2026-12-20 00:00:00", Day, 8},
		{AllTime, time.Date(2025, 3, 9, 0, 0, 0, 0, time.UTC), "2025-03-01 00:00:00", Month, 22},
		{AllTime, time.Time{}, "2026-12-27 00:00:00", Day, 1}, // no clicks yet
	} {
		from, to, g := window(tt.iv, now, tt.first)
		if from.Format(time.DateTime) != tt.start || g != tt.g || count(from, to, g) != tt.n {
			t.Errorf("%s: from %s, %s, %d steps; want %s, %s, %d",
				tt.iv, from.Format(time.DateTime), g, count(from, to, g), tt.start, tt.g, tt.n)
		}
	}
}

func TestContinents(t *testing.T) {
	seen := map[string]string{}
	for cont, codes := range continents {
		for cc := range strings.FieldsSeq(codes) {
			if other, ok := seen[cc]; ok {
				t.Errorf("%s is in %s and %s", cc, other, cont)
			}
			seen[cc] = cont
		}
	}
	for _, cc := range []string{"IN", "US", "DE", "BR", "AU", "NG", "RU"} {
		if seen[cc] == "" {
			t.Errorf("%s has no continent", cc)
		}
	}
	if !strings.HasPrefix(continentExpr, "transform(country, ['AO',") {
		t.Errorf("continentExpr = %.40s", continentExpr)
	}
}

func TestBack(t *testing.T) {
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		g    Granularity
		n    int
		want time.Time
	}{
		{Hour, 24, time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)},
		{Day, 7, time.Date(2026, 2, 22, 0, 0, 0, 0, time.UTC)},
		{Month, 12, time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if got := back(from, c.g, c.n); !got.Equal(c.want) {
			t.Errorf("back(%s, %d) = %v, want %v", c.g, c.n, got, c.want)
		}
	}
}
