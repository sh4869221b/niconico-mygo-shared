package density

import (
	"slices"
	"testing"
	"time"
)

func TestEndPolicy(t *testing.T) {
	times := []int{-1, 0, 999, 1000, 1999, 2000, 2001}
	at := func(i int) time.Duration { return time.Duration(times[i]) * time.Millisecond }
	for _, tc := range []struct {
		end  End
		want []int
		peak int
	}{
		{ExcludeEnd, []int{2, 2}, 2}, {IncludeEnd, []int{2, 3}, 3},
	} {
		h := Count(2*time.Second, time.Second, tc.end, len(times), at)
		if !slices.Equal(h.Counts, tc.want) || h.Peak != tc.peak {
			t.Error(h)
		}
	}
}

func TestIntervals(t *testing.T) {
	const duration = 5250 * time.Millisecond
	if Step(duration, 100) != time.Second || Step(duration, 2) != 3*time.Second || Step(100*time.Second, 100) != time.Second || Step(100*time.Second+1, 100) != 2*time.Second {
		t.Error("unexpected step")
	}
	h := Count(duration, Step(duration, 100), ExcludeEnd, 3, func(i int) time.Duration { return duration + time.Duration(i-1) })
	if a, b := h.Interval(5); a != 5*time.Second || b != duration || h.Peak != 1 || h.Counts[5] != 1 {
		t.Error(a, b, h)
	}
	if zero := Count(0, Step(0, 100), ExcludeEnd, 0, nil); len(zero.Counts) != 0 || zero.Peak != 0 {
		t.Error(zero)
	}
}
