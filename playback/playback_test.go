package playback

import (
	"math"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestClock(t *testing.T) {
	for d, want := range map[time.Duration]string{-1: "0:00", 0: "0:00", time.Minute - 1: "0:59", time.Hour - 1: "59:59", time.Hour: "1:00:00", 25*time.Hour + time.Second: "25:00:01"} {
		if got := FormatTime(d); got != want {
			t.Errorf("%v: %s", d, got)
		}
	}
	if FormatMinutes(3601) != "60:01" || FormatDuration(0) != "—" || FormatDuration(time.Second) != "0:01" {
		t.Error("length display")
	}
}

func TestVideoBounds(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 640, H: 480}
	if got := VideoBounds(r, 0, 100); got != r {
		t.Errorf("invalid video changed bounds: %+v", got)
	}
	// ARM64 may fuse the multiply and subtract when centering a 1/3-scale
	// picture. Compare within a fraction of a pixel while preserving the
	// exact production calculation from both players.
	got := VideoBounds(r, 1920, 1080)
	t.Logf("scaled picture: %+v", got)
	for _, delta := range []float32{got.X - 10, got.Y - 80, got.W - 640, got.H - 360} {
		if !(math.Abs(float64(delta)) < 0.0001) {
			t.Fatalf("picture fit: %+v", got)
		}
	}
}
