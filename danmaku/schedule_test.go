package danmaku

import (
	"testing"
	"time"
)

func TestScheduleUsesDisplayPeriodAtAnyPlaybackRate(t *testing.T) {
	for _, rate := range []float64{0.5, 1, 2, 3} {
		var s frameSchedule
		s.configure(50, false)
		t0 := time.Unix(100, 0)
		s.moving = true
		for _, tc := range []struct {
			elapsed time.Duration
			advance bool
			wait    time.Duration
		}{
			{0, true, 20},
			{7, false, 13},
			{19, false, 1},
			{20, true, 20},
			{103, true, 17}, // skip missed frames without moving the phase
			{117, false, 3},
		} {
			now := t0.Add(tc.elapsed * time.Millisecond)
			if got := s.shouldAdvance(now, rate, true, false); got != tc.advance {
				t.Fatalf("rate %v at %d ms: advance=%t", rate, tc.elapsed, got)
			} else if got {
				s.recordSample(now)
			}
			if wait, wake := s.nextWake(now, 0, false); !wake || wait != tc.wait*time.Millisecond {
				t.Fatalf("rate %v at %d ms: wait=%v wake=%v", rate, tc.elapsed, wait, wake)
			}
		}
	}
}

func TestScheduleDiscontinuitiesAndFixedBoundaries(t *testing.T) {
	now := time.Unix(100, 0)
	var s frameSchedule
	s.configure(30, true)
	s.moving = true
	s.shouldAdvance(now, 1, true, false)
	s.recordSample(now)
	now = now.Add(time.Millisecond)
	if s.shouldAdvance(now, 1, true, false) {
		t.Fatal("early tick advanced")
	}
	if !s.shouldAdvance(now, 2, true, false) {
		t.Fatal("speed change throttled")
	}
	s.recordSample(now)
	if !s.shouldAdvance(now, 2, true, true) {
		t.Fatal("rewind throttled")
	}
	s.recordSample(now)
	if !s.shouldAdvance(now, 2, false, false) {
		t.Fatal("pause throttled")
	}
	s.recordSample(now)
	if _, wake := s.nextWake(now, 0, false); wake {
		t.Fatal("paused layer requested a frame")
	}
	s.configure(0, false)
	s.shouldAdvance(now, 2, true, false)
	s.recordSample(now)
	if delay, wake := s.nextWake(now, 0, false); !wake || delay != 0 {
		t.Fatal("missing display refresh")
	}
	s.moving = false
	s.recordSample(now)
	for _, tc := range []struct {
		name    string
		active  bool
		pending []Cue
		wait    time.Duration
	}{
		{"gap", false, []Cue{{Start: 3000}}, time.Second},
		{"arrival", true, []Cue{{Start: 1100}}, 50 * time.Millisecond},
		{"expiry", true, []Cue{{Start: 3000}}, 500 * time.Millisecond},
		{"last expiry", true, nil, 500 * time.Millisecond},
		{"finished", false, nil, 0},
		{"early timer", false, []Cue{{Start: 1001}}, time.Millisecond},
		{"long gap", false, []Cue{{Start: 86400000}}, time.Hour},
	} {
		d := Overlay{Last: 1000, nextExpiry: 2000}
		if tc.active {
			d.Active = []Label{{}}
		}
		until, pending := d.untilChange(tc.pending)
		got, wake := s.nextWake(now, until, pending)
		if got != tc.wait || wake != (tc.wait > 0) {
			t.Errorf("%s wait=%v wake=%v", tc.name, got, wake)
		}
	}
}
