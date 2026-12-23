package danmaku

import (
	"slices"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// Synthetic numeric extents isolate placement from platform text shaping.
func checkpointStream() ([]Cue, ui.Rect, map[MeasureKey]Metrics) {
	cs := replayCase{name: "mixed", total: 15000, live: 1000}.stream()
	r := ui.Rect{W: 1920, H: 1080}
	m := make(map[MeasureKey]Metrics, len(cs))
	for i, c := range cs {
		m[c.MeasureKey()] = Metrics{Width: float32(80 + i%59*10), Height: float32(26 + i%23), FontSize: 26, FitWidth: r.W}
	}
	return cs, r, m
}

func BenchmarkCheckpointPlayback(b *testing.B) {
	cs, r, m := checkpointStream()
	cuts := placementCuts(cs)
	for _, kind := range []string{"repeat", "miss", "boundary"} {
		b.Run(kind, func(b *testing.B) {
			d := Overlay{Width: r.W, Height: r.H, Measures: m}
			// Visit the first four intervals through their last entrance.
			for _, cut := range cuts[:4] {
				d.advance(r, cs, cut-1, nil)
			}
			var samples []time.Duration
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				j := i % 4
				at := cuts[j] - 1
				if kind == "repeat" {
					at -= 1100
				}
				if kind == "miss" {
					at = cuts[6+i%8] - 1000
				}
				if kind == "boundary" {
					at = cuts[i%len(cuts)] - 1
				}
				d.RebuildActive()
				start := time.Now()
				d.advance(r, cs, at, nil)
				if kind != "boundary" {
					d.advance(r, cs, at+33, nil)
				}
				samples = append(samples, time.Since(start))
				i++
			}
			slices.Sort(samples)
			b.ReportMetric(float64(samples[len(samples)-1-len(samples)/100].Nanoseconds()), "p99-ns")
		})
	}
}

func TestCheckpointSeekAndContinue(t *testing.T) {
	cs, r, m := checkpointStream()
	cuts := placementCuts(cs)
	d := Overlay{Width: r.W, Height: r.H, Measures: m}
	ref := Overlay{Width: r.W, Height: r.H, Measures: m}
	check := func(ms int64) {
		ref.checkpoints = checkpoints{}
		ref.advance(r, cs, ms, nil)
		d.advance(r, cs, ms, nil)
		if d.Next != ref.Next || !slices.Equal(d.Active, ref.Active) || d.nextExpiry != ref.nextExpiry {
			t.Fatalf("%d: %d/%d active, next %d/%d", ms, len(d.Active), len(ref.Active), d.Next, ref.Next)
		}
	}
	for _, at := range cuts[:4] {
		check(at - 1)
	}
	if len(d.checkpoints.recent) != 3 {
		t.Fatal("missing complete intervals", len(d.checkpoints.recent))
	}
	for _, at := range []int64{cuts[0] - 900, cuts[0], cuts[0] - 1, cuts[1] + 100, 0, cuts[2] - 30, cuts[3] + 1000, cuts[0] - 2000} {
		d.RebuildActive()
		ref.RebuildActive()
		for _, ms := range []int64{at, at, at + 33, at + 1300} {
			check(ms)
		}
	}
	d.Refilter()
	if len(d.checkpoints.recent) > 0 {
		t.Fatal("cache survived filtering")
	}
}

func TestCheckpointBoundsAndInvalidation(t *testing.T) {
	cs, r, m := checkpointStream()
	d := Overlay{Width: r.W, Height: r.H, Measures: m}
	cuts := placementCuts(cs)
	d.advance(r, cs, cuts[0]-1500, nil)
	d.advance(r, cs, cuts[0], nil)
	if d.checkpoints.rows != 0 {
		t.Fatal("partial interval saved")
	}
	for _, cut := range cuts[1:] {
		d.advance(r, cs, cut-1, nil)
		if d.checkpoints.rows > maxCheckpointRows || len(d.checkpoints.recent) > maxCheckpoints {
			t.Fatal("unbounded cache")
		}
	}
	if len(d.checkpoints.recent) == 0 || d.checkpoints.recent[0].cut == cuts[0] {
		t.Fatal("eviction")
	}
	r.W -= 16
	d.advance(r, cs, 100, nil)
	if d.checkpoints.rows != 0 {
		t.Fatal("stale geometry")
	}
	d.advance(r, cs, cuts[0]-1, nil)
	d.advance(r, cs, cuts[0], nil)
	if d.checkpoints.rows == 0 {
		t.Fatal("test expected a full interval")
	}
	d.SetFontSize(32)
	if d.checkpoints.rows != 0 {
		t.Fatal("stale font")
	}
}
