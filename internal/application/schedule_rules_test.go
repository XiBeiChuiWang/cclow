package application

import (
	"errors"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestSchedulePreviewKeepsLocalTimeAcrossDST(t *testing.T) {
	before := time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)
	times, err := PreviewSchedule("0 9 * * 1", "America/New_York", before, 2)
	if err != nil || len(times) != 2 || !times[0].Equal(time.Date(2026, 3, 9, 13, 0, 0, 0, time.UTC)) ||
		!times[1].Equal(time.Date(2026, 3, 16, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("wrong weekly preview: %v %v", times, err)
	}
}

func TestSchedulePreviewRejectsInvalidOrImpossibleTime(t *testing.T) {
	for _, c := range [][2]string{
		{"0 0 31 2 *", "Asia/Shanghai"}, {"0 0 * * * *", "UTC"}, {"@every 5s", "UTC"},
		{"0 8 * * *", "Local"}, {"0 8 * * *", "Invalid/Zone"},
	} {
		if _, err := PreviewSchedule(c[0], c[1], time.Now(), 1); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("accepted %v: %v", c, err)
		}
	}
}
