package danmaku

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

type testClock struct {
	at                                   time.Duration
	rate                                 float64
	reads                                int
	stopped, waiting, loading, preparing bool
}

func (s *testClock) Position() time.Duration { s.reads++; return s.at }
func (s *testClock) Rate() float64           { return s.rate }
func (s *testClock) Playing() bool           { return !s.stopped }
func (s *testClock) Buffering() bool         { return s.waiting }
func (s *testClock) Ready() bool             { return !s.loading }
func (s *testClock) Preparing() bool         { return s.preparing }

func movieCue(pos Position, at int64) Cue {
	span := int64(ScrollLifetime)
	if pos != Scroll {
		span = FixedLifetime
	}
	return Cue{Body: "流れる字幕", Start: at, End: at + span, Style: Style{Position: pos, Size: 26, RGB: 0xffffff}}
}

func TestVideoClockPaintOnlyAndStops(t *testing.T) {
	for _, rate := range []float64{1, 2} {
		var d Overlay
		c := &testClock{rate: rate}
		visible := true
		builds := 0
		cues := []Cue{movieCue(Scroll, 0)}
		r := ui.Rect{W: 320, H: 180}
		w := ui.NewTester(func(ctx *ui.Context) {
			builds++
			if visible {
				d.DrawVideo(ctx, r, cues, c, 0, nil)
			} else {
				d.StopVideo()
			}
		}, 320, 180)
		mark := builds
		c.reads = 0
		for i := 1; i <= 30; i++ {
			c.at = time.Duration(float64(i) * rate * float64(time.Second) / 60)
			w.Advance(time.Second / 60)
			if d.Last != c.at.Milliseconds() {
				t.Fatalf("frame %d at %gx got %d want %v", i, rate, d.Last, c.at)
			}
		}
		if c.reads != 30 || builds != mark {
			t.Fatalf("position reads %d, extra builds %d", c.reads, builds-mark)
		}
		idle := func(what string) {
			t.Helper()
			reads := c.reads
			w.Advance(time.Second)
			if c.reads != reads || w.FramePending() {
				t.Fatalf("still drawing while %s: %d", what, c.reads-reads)
			}
		}
		c.waiting = true
		w.Frame()
		idle("buffering")
		c.waiting = false
		c.stopped = true
		w.Frame()
		idle("paused")
		c.stopped = false
		w.Frame()
		w.SetWindowHidden(true)
		idle("hidden")
		c.at = 1500 * time.Millisecond
		w.SetWindowHidden(false)
		w.Advance(time.Second / 30)
		if d.Last != 1500 {
			t.Fatal("didn't read resumed position", d.Last)
		}
		visible = false
		w.Frame()
		idle("comments off")
		visible = true
		c.preparing = true
		w.Frame()
		idle("preparing")
		c.preparing = false
		c.loading = true
		w.Frame()
		idle("not ready")
		c.loading = false
		w.Frame()
		d.StopVideo()
		w.Advance(time.Second / 30)
		idle("detached")
	}
}

func TestVideoFixedBoundariesOnRetainedLayer(t *testing.T) {
	for _, rate := range []float64{1, 2} {
		c := &testClock{rate: rate}
		var d Overlay
		cues := []Cue{movieCue(Top, 1000)}
		requests := 0
		w := ui.NewTester(func(ctx *ui.Context) {
			requests++
			d.DrawVideo(ctx, ui.Rect{W: 320, H: 180}, cues, c, 0, nil)
		}, 320, 180)
		c.reads = 0
		requests = 0
		for _, ms := range []int64{1000, FixedLifetime} {
			w.Advance(time.Duration(ms*int64(time.Millisecond)/int64(rate)) - time.Millisecond)
			if c.reads != 0 {
				t.Fatal("polled fixed-only gap", c.reads)
			}
			c.at += time.Duration(ms) * time.Millisecond
			w.Advance(time.Millisecond)
			if requests != 0 || c.reads != 1 || (len(d.Active) > 0) != (ms == 1000) {
				t.Fatalf("at %v builds %d samples %d active %d", c.at, requests, c.reads, len(d.Active))
			}
			c.reads = 0
		}
		w.Advance(2 * time.Second)
		if c.reads != 0 {
			t.Fatal("active beyond last exit")
		}
	}
}

func TestVideoLimitUnderFasterBuilds(t *testing.T) {
	for _, rate := range []float64{1, 2} {
		c := &testClock{rate: rate}
		var d Overlay
		limit := 30
		r := ui.Rect{W: 320, H: 180}
		cues := []Cue{movieCue(Scroll, 0)}
		w := ui.NewTester(func(ctx *ui.Context) { d.DrawVideo(ctx, r, cues, c, limit, nil) }, 400, 200)
		ticks := 0
		for i := 1; i <= 120; i++ {
			old := d.Last
			c.at = time.Second * time.Duration(i) * time.Duration(rate) / 120
			w.Advance(time.Second*time.Duration(i)/120 - time.Second*time.Duration(i-1)/120)
			w.Frame()
			if d.Last != old {
				ticks++
			}
		}
		if ticks != 30 {
			t.Fatalf("%gx updated %d times", rate, ticks)
		}
		c.at = 2*time.Second + time.Millisecond
		d.RebuildActive()
		w.Frame()
		if d.Last != 2001 {
			t.Fatal("seek throttled", d.Last)
		}
		c.at = 2*time.Second + 7*time.Millisecond
		limit = 60
		w.Frame()
		if d.Last != 2007 {
			t.Fatal("limit change throttled", d.Last)
		}
		r.W = 380
		c.at += time.Millisecond
		w.Frame()
		if d.Width != 380 || d.Last != 2008 {
			t.Fatal("resize ignored")
		}
		d.Refilter()
		cues = []Cue{movieCue(Bottom, 1200)}
		w.Frame()
		if len(d.Active) != 1 || d.Active[0].Style.Position != Bottom {
			t.Fatal("filter ignored")
		}
	}
}

type stillMovie struct {
	calls atomic.Int64
	ahead chan struct{}
}

func (s *stillMovie) Next() (ui.VideoFrame, error) {
	// NewVideoPlayer consumes one picture, fills videoAhead (two)
	// and decodes one more before blocking on the full queue.
	if s.calls.Add(1) == 4 {
		close(s.ahead)
	}
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 2, 2)), Duration: 30 * time.Second}, nil
}
func (*stillMovie) Rewind() error { return nil }

func TestPaintOnlyDoesNotPullVideo(t *testing.T) {
	dec := &stillMovie{ahead: make(chan struct{})}
	v, err := ui.NewVideoPlayer(dec)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	var d Overlay
	var builds int
	cues := []Cue{movieCue(Scroll, 0)}
	w := ui.NewTester(func(c *ui.Context) {
		builds++
		ui.Video(c, v).Fill()
		d.DrawVideo(c, ui.Rect{W: 320, H: 180}, cues, v, 0, nil)
	}, 320, 180)
	w.Advance(100 * time.Millisecond)
	select {
	case <-dec.ahead:
	case <-time.After(5 * time.Second):
		t.Fatal("decoder did not prefetch")
	}
	start, n, reads := d.Last, builds, dec.calls.Load()
	w.Advance(500 * time.Millisecond)
	if d.Last <= start || n != builds || dec.calls.Load() != reads {
		t.Fatalf("clock %d -> %d builds %d -> %d reads %d -> %d", start, d.Last, n, builds, reads, dec.calls.Load())
	}
}

func TestVideoMonitorChangeAndPrewarm(t *testing.T) {
	for _, cap := range []int{0, 30, 60, 120} {
		c := &testClock{rate: 2}
		var d Overlay
		cues := []Cue{movieCue(Scroll, 0), movieCue(Scroll, 2100)}
		cues[1].Body = "次の弾幕"
		w := ui.NewTester(func(ctx *ui.Context) {
			d.DrawVideo(ctx, ui.Rect{W: 320, H: 180}, cues, c, cap, nil)
		}, 320, 180)
		if _, ok := d.Prewarm.Prepared[cues[1].MeasureKey()]; !ok {
			t.Fatal("missing lookahead before next entrance")
		}
		// Simulate callbacks at two display rates without changing media
		// speed. Include faster view builds from unrelated video controls.
		for _, hz := range []int{60, 144} {
			ticks := 0
			for i := 1; i <= hz/2; i++ {
				prev := d.Last
				step := time.Second*time.Duration(i)/time.Duration(hz) - time.Second*time.Duration(i-1)/time.Duration(hz)
				c.at += step * 2
				w.Advance(step)
				w.Frame()
				if prev != d.Last {
					ticks++
				}
			}
			want := hz / 2
			if cap > 0 {
				want = min(want, cap/2)
			}
			if ticks != want {
				t.Fatalf("%d Hz, limit %d, updates %d want %d", hz, cap, ticks, want)
			}
		}
	}
}

func TestLookaheadMediaWindow(t *testing.T) {
	for _, tc := range []struct {
		rate float64
		ms   int64
	}{{.5, 2500}, {1, 2500}, {1.5, 3750}, {2, 5000}, {3, 7500}, {8, 7500}} {
		var d Overlay
		clock := testClock{rate: tc.rate}
		cues := []Cue{movieCue(Scroll, tc.ms), movieCue(Scroll, tc.ms+1)}
		cues[1].Body = "later"
		r := ui.Rect{W: 320, H: 180}
		rec := ui.NewRecorder(func(ctx *ui.Context) { d.DrawVideo(ctx, r, cues, &clock, 0, nil) }, ui.RecorderOptions{Width: 320, Height: 180})
		rec.Frame(0)
		d.PrepareUpcoming(cues, 0, func() bool { return true }, nil)
		if _, ok := d.Prewarm.Prepared[cues[0].MeasureKey()]; !ok || len(d.Prewarm.Prepared) != 1 {
			t.Fatal(tc, d.Prewarm.Prepared)
		}
		clock.rate = 1
		clock.stopped = true
		rec.Frame(time.Second)
		if tc.rate > 1 && len(d.Prewarm.Prepared) > 0 {
			t.Fatal("old rate retained")
		}
		d.RebuildActive()
		clock.at = time.Duration(tc.ms) * time.Millisecond
		rec.Frame(time.Second * 2)
		if len(d.Active) != 1 || len(d.Prewarm.Prepared) > 0 {
			t.Fatal(tc)
		}
		rec.Close()
	}
}

func TestFastVideoPrewarmCapsAndCancellation(t *testing.T) {
	cs := replayCase{name: "wave", total: 1500, live: 1500}.stream()
	d := Overlay{Width: 640, Height: 360, Last: 1200}
	d.video = videoFrames{running: true, rate: 2}
	allow := func() bool { return true }
	for i, want := range []int{4, 12, 28} {
		d.PrepareUpcoming(cs, d.Last, allow, nil)
		if len(d.Prewarm.Prepared) != want {
			t.Fatal(i, len(d.Prewarm.Prepared))
		}
	}
	for range 40 {
		d.PrepareUpcoming(cs, d.Last, allow, nil)
	}
	if len(d.Prewarm.Prepared) != maxVideoPrepared {
		t.Fatal(len(d.Prewarm.Prepared))
	}
	d.Prewarm.Reset()
	key := cs[0].MeasureKey()
	for i := 1; i < 1200; i++ {
		cs[i].Body = cs[0].Body
	}
	start := &StartMetrics{ThroughMS: 6000, Entries: map[MeasureKey]Metrics{key: {}}}
	for range 15 {
		left := 90
		d.PrepareUpcoming(cs, d.Last, func() bool { left--; return left >= 0 }, start)
	}
	if _, ok := d.Prewarm.Prepared[cs[1200].MeasureKey()]; !ok {
		t.Fatal("stalled on duplicate prefix")
	}
	if _, ok := d.Prewarm.Prepared[key]; ok {
		t.Fatal("duplicated batch")
	}
	d.PrepareUpcoming(cs, d.Last, allow, nil)
	if _, ok := d.Prewarm.Prepared[key]; !ok {
		t.Fatal("ignored canceled batch")
	}
	d.Prewarm.Reset()
	d.PrepareUpcoming(cs, d.Last, func() bool { return false }, nil)
	if len(d.Prewarm.Prepared) != 0 || d.Prewarm.scanned != 0 {
		t.Fatal("exceeded budget")
	}
}

func TestReservationSharesFastVideoBudget(t *testing.T) {
	cs := replayCase{name: "wave", total: 500, live: 500}.stream()
	d := Overlay{Width: 640, Height: 360, Last: 1200}
	d.video = videoFrames{running: true, rate: 2}
	r := ui.Rect{W: d.Width, H: d.Height}
	now := time.Now()
	p := &d.Prewarm
	p.reservedFrame, p.drawFrame, p.reserved = now, now, measureBudget
	d.PrepareFrame(r, 0, cs, d.Last, now, p.Revision, nil)
	if len(p.Prepared) != 0 {
		t.Fatal("spent the reservation budget twice")
	}
	p.quota, p.reservedCount = maxVideoMeasures, 4
	d.PrepareUpcoming(cs, d.Last, func() bool { return true }, nil)
	if len(p.Prepared) != 12 {
		t.Fatal(len(p.Prepared))
	}
}
