//go:build windows

package playback_test

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui/video"
)

// The native engine can accept 2x and report the new rate while the
// media clock and picture both remain stuck at the previous position.
// Drive Video with a real local decoder and wait for the fixture's change
// from red to blue. No display timing or audio device is required.
func TestNativeRateAdvances(t *testing.T) {
	for _, method := range []string{"TrySetRate", "SetRate"} {
		t.Run(method, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			player, err := video.Open(filepath.Join("..", "mygo", "ui", "video", "testdata", "start-video.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			defer player.Close()
			view := ui.NewTester(func(c *ui.Context) { ui.Video(c, player).Fill() }, 64, 48)
			tick := time.NewTicker(15 * time.Millisecond)
			defer tick.Stop()
			guard := time.NewTimer(time.Minute)
			defer guard.Stop()
			var at time.Duration
			for {
				view.Frame()
				if err := player.Err(); err != nil {
					t.Fatal(err)
				}
				now := player.Position()
				if player.Ready() && now >= 80*time.Millisecond {
					pixel := view.Image().RGBAAt(32, 24)
					switch {
					case at == 0:
						if pixel.R < 180 {
							t.Fatalf("expected red before the rate change, got %v at %v", pixel, now)
						}
						at = now
						if method == "TrySetRate" {
							if err := player.TrySetRate(2); err != nil {
								t.Fatal(err)
							}
						} else {
							player.SetRate(2)
						}
					case now >= time.Second && now > at && pixel.B > 180:
						t.Logf("changed at %v, reached %v with a blue picture", at, now)
						return
					}
				}
				select {
				case <-tick.C:
				case <-guard.C:
					t.Fatalf("clock or video did not advance, changed at %v, now %v, rate %v, ready %v", at, now, player.Rate(), player.Ready())
				}
			}
		})
	}
}
