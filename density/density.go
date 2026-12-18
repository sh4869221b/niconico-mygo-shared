// Package density counts filtered comments in whole-second media intervals.
package density

import "time"

// End controls whether a comment at the exact duration belongs in the last bin.
type End uint8

const (
	ExcludeEnd End = iota
	IncludeEnd
)

// Step returns the smallest whole-second width for at most columns bins.
func Step(duration time.Duration, columns int) time.Duration {
	if duration <= 0 || columns <= 0 {
		return 0
	}
	seconds := 1 + (duration-1)/time.Second/time.Duration(columns)
	if seconds > (1<<63-1)/time.Second {
		return duration
	}
	return seconds * time.Second
}

type Histogram struct {
	Duration, Step time.Duration
	Counts         []int
	Peak           int
}

// Count reads n recorded times without allocating a second list. Supply the
// width from Step and invalidate the result when the filter or input changes.
func Count(duration, step time.Duration, end End, n int, at func(int) time.Duration) Histogram {
	h := Histogram{Duration: duration, Step: step}
	if duration <= 0 || step <= 0 {
		return h
	}
	h.Counts = make([]int, 1+(duration-1)/step)
	for i := 0; i < n; i++ {
		t := at(i)
		if t < 0 || t > duration || t == duration && end != IncludeEnd {
			continue
		}
		bin := min(int(t/step), len(h.Counts)-1)
		h.Counts[bin]++
		h.Peak = max(h.Peak, h.Counts[bin])
	}
	return h
}

// Interval returns the bounds of bin i, including a partial final second.
func (h Histogram) Interval(i int) (time.Duration, time.Duration) {
	start := time.Duration(i) * h.Step
	return start, start + min(h.Step, h.Duration-start)
}
