package queue

import (
	"testing"
	"time"
)

func TestWindowOpen(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 1, 1, h, m, 0, 0, time.UTC) }
	for _, tc := range []struct {
		start, end string
		now        time.Time
		want       bool
	}{
		{"", "", at(12, 0), true},
		{"22:00", "06:00", at(23, 0), true},
		{"22:00", "06:00", at(12, 0), false},
		{"09:00", "17:00", at(9, 0), true},
		{"09:00", "17:00", at(17, 0), false},
	} {
		if got := WindowOpen(tc.start, tc.end, tc.now); got != tc.want {
			t.Errorf("%s-%s at %s: %v", tc.start, tc.end, tc.now.Format("15:04"), got)
		}
	}
}
