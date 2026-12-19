package danmaku

import (
	"fmt"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// First times the first frame of a fresh overlay and recorder (the process
// stays warm). Seek times only the backward step from 1700 to 1500 ms.
// Paused repeats a frame without changing media time.
func BenchmarkOverlayPaths(b *testing.B) {
	for _, count := range []int{256, 4200} {
		rows := make([]timedComment, count)
		for i := range rows {
			rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %04d", i), VposMs: 1000}
			if i%9 == 0 {
				rows[i].Commands = []string{"ue"}
			} else if i%9 == 1 {
				rows[i].Commands = []string{"shita"}
			}
		}
		cues := makeDanmakuCues(rows)
		for _, kind := range []string{"First", "Seek", "Paused"} {
			b.Run(fmt.Sprint(count, "/", kind), func(b *testing.B) {
				var d Overlay
				var ms int64 = 1700
				newRec := func() *ui.Recorder {
					return ui.NewRecorder(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
				}
				rec := newRec()
				rec.Frame(0)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if kind == "First" {
						b.StopTimer()
						rec.Close()
						d = Overlay{}
						rec = newRec()
						b.StartTimer()
					}
					if kind == "Seek" {
						b.StopTimer()
						ms = 1700
						rec.Frame(time.Duration(2*i+1) * time.Millisecond)
						ms = 1500
						b.StartTimer()
					}
					rec.Frame(time.Duration(2*i+2) * time.Millisecond)
					if len(d.Active) != count {
						b.Fatal(len(d.Active))
					}
				}
				rec.Close()
			})
		}
	}
}

// Alternate between two playback positions or two filters after warming
// both. The visible interval is small compared with the retained video.
func BenchmarkOverlayRebuild(b *testing.B) {
	rows := make([]timedComment, 15000)
	for i := range rows {
		rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %05d", i), VposMs: int64(i) * 25}
		switch i % 13 {
		case 0:
			rows[i].Commands = []string{"ue", "big"}
		case 1:
			rows[i].Commands = []string{"shita"}
		}
	}
	all := makeDanmakuCues(rows)
	for _, action := range []string{"Seek", "Refilter"} {
		b.Run(action, func(b *testing.B) {
			var d Overlay
			cues, ms := all, int64(6000)
			r := ui.Rect{W: 960, H: 540}
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			frame := func(i int) {
				if action == "Seek" {
					ms = 6000 + int64(i%2)*6000
				} else {
					d.Refilter()
					cues = all[i%2:]
				}
				rec.Frame(time.Duration(i) * time.Second / 60)
			}
			frame(0)
			frame(1)
			b.ReportAllocs()
			for i := 2; b.Loop(); i++ {
				frame(i)
			}
			if len(d.Active) == 0 {
				b.Fatal("empty replay")
			}
		})
	}
}
