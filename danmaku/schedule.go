package danmaku

import "time"

// frameSchedule only decides when a retained layer should sample again.
// It never advances media time. The clock adapter supplies every position.
type frameSchedule struct {
	limit                    int
	rate                     float64
	running, moving, sampled bool
	due                      time.Time
}

func (s *frameSchedule) configure(limit int, invalidated bool) {
	if invalidated || limit != s.limit {
		s.due = time.Time{}
	}
	s.limit = limit
}

func (s *frameSchedule) shouldAdvance(now time.Time, rate float64, running, rewind bool) bool {
	if running != s.running || rate != s.rate || rewind || !running {
		s.due = time.Time{}
	}
	s.running, s.rate = running, rate
	return s.due.IsZero() || !now.Before(s.due)
}

func (s *frameSchedule) recordSample(now time.Time) {
	s.sampled = true
	if !s.running || !s.moving || s.limit <= 0 {
		s.due = time.Time{}
		return
	}
	// Preserve the phase across late callbacks without catching up missed
	// frames in a loop. Playback speed does not scale the FPS cap.
	period := time.Second / time.Duration(min(s.limit, 1000))
	if s.due.IsZero() {
		s.due = now
	}
	s.due = now.Add(period - now.Sub(s.due)%period)
}

// A zero delay with wake=true requests the next display refresh. For a
// fixed caption or gap, wake at the first change in media time and sample
// the clock again, even if playback stalled or the timer fired early.
func (s *frameSchedule) nextWake(now time.Time, untilMS int64, pending bool) (delay time.Duration, wake bool) {
	if !s.running {
		return 0, false
	}
	if s.moving {
		if s.limit <= 0 {
			return 0, true
		}
		return s.due.Sub(now), true
	}
	if !pending {
		return 0, false
	}
	ns := float64(untilMS) * float64(time.Millisecond) / s.rate
	return time.Duration(max(float64(time.Millisecond), min(ns, float64(time.Hour)))), true
}
