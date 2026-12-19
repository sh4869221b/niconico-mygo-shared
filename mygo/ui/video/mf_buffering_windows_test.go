//go:build windows && (amd64 || arm64)

package video

import (
	"math"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/media"
)

func TestMediaFoundationHLSWait(t *testing.T) {
	e := mfEngine{state: media.Ready}
	wakes := 0
	e.SetWake(func() { wakes++ })
	check := func(label string, want media.State) {
		t.Helper()
		if got, err := e.State(); got != want || err != nil {
			t.Fatalf("%s: state %v, err %v; want %v", label, got, err, want)
		}
	}

	// WAITING followed by CANPLAYTHROUGH, without PLAYING or CANPLAY.
	// Queued pictures can still arrive at a stationary clock.
	e.event(eventWaiting, 0, 0)
	e.observeResume(4, true)
	e.event(eventCanPlayThrough, 0, 0)
	e.observeResume(5.25, false)
	e.observeResume(5.25, true)
	check("stalled", media.Buffering)
	if wakes != 1 {
		t.Fatalf("got %d wakes, want just the wait", wakes)
	}
	e.event(eventCanPlayThrough, 0, 0)
	e.observeResume(5.3, false)
	check("clock without a picture", media.Buffering)
	e.observeResume(5.3, true)
	check("advancing", media.Ready)

	// A second wait cancels a pending recovery, even if a clock read
	// was in progress when the event arrived.
	e.event(eventWaiting, 0, 0)
	e.event(eventCanPlayThrough, 0, 0)
	e.observeResume(6, true)
	e.event(eventWaiting, 0, 0)
	e.observeResume(6.1, true)
	e.observeResume(6.2, true)
	check("waiting again", media.Buffering)
	e.event(eventCanPlayThrough, 0, 0)
	e.observeResume(6.3, true)
	e.seekSince = time.Now()
	e.observeResume(9, true)
	check("seeking", media.Buffering)
	e.event(eventSeeked, 0, 0)
	for _, clock := range []float64{math.NaN(), -1, 9, math.Inf(1), 9} {
		e.observeResume(clock, true)
		check("paused after seek", media.Buffering)
	}
	e.observeResume(9.1, true)
	check("resumed after seek", media.Ready)
}

func TestMediaFoundationHLSWaitOtherEvents(t *testing.T) {
	for _, tc := range []struct {
		event uint32
		want  media.State
	}{
		{eventPlaying, media.Ready},
		{eventCanPlay, media.Ready},
		{eventEnded, media.Ended},
		{eventError, media.Failed},
	} {
		e := mfEngine{state: media.Ready}
		e.event(eventWaiting, 0, 0)
		e.event(eventCanPlayThrough, 0, 0)
		e.observeResume(1, true)
		e.event(tc.event, 0, 0)
		if got, _ := e.State(); got != tc.want {
			t.Fatalf("event %d: got %v, want %v", tc.event, got, tc.want)
		}
		e.observeResume(2, true)
		if got, _ := e.State(); got != tc.want {
			t.Fatalf("event %d: got %v, want %v", tc.event, got, tc.want)
		}
	}
}
