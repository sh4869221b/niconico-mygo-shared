package danmaku

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
	"testing"
)

// A burst of simultaneous comments exercises both first-fit and overflow.
func BenchmarkDanmakuLanes(b *testing.B) {
	var p placement
	// Repeat a bounded group, retaining the benchmark's mixed heights.
	cues := make([]Cue, 256)
	for i := range cues {
		start := int64(i/16) * 10
		cues[i] = Cue{Start: start, End: start + 3000, Style: Style{Position: Position(i % 3)}}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j := i % len(cues)
		if j == 0 {
			p.restart(cues, 0, true)
		}
		if cues[j].Style.Position == Scroll {
			p.fixedPath(cues, j)
		}
		p.place(cues, j, j, Metrics{Width: float32(30 + i%999), Height: float32(17 + i%44)}, 960, 540)
	}
}

// Isolate the placement index from shaping and painting. Use mixed
// scrolling and fixed captions, as in Desktop's seek benchmark.
func BenchmarkDanmakuSeekLanes(b *testing.B) {
	for _, tc := range []struct {
		name string
		step int64
	}{{"Burst", 0}, {"Dense", 10}, {"Seek", 25}, {"Normal", 200}} {
		b.Run(tc.name, func(b *testing.B) {
			items := make([]plannedComment, 320)
			for i := range items {
				at := int64(i) * tc.step
				box := Box{Start: at, End: at + ScrollLifetime, Width: float32(150 + i%16*24), Height: float32(36 + i%3*16)}
				items[i] = plannedComment{Box: box}
				if i%13 < 2 {
					items[i].position = []Position{Top, Bottom}[i%13]
					items[i].End = at + FixedLifetime
				}
			}
			d, cues := measuredOverlay(960, 540, items)
			b.ReportAllocs()
			for b.Loop() {
				d.placement.restart(cues, 0, true)
				for i, c := range cues {
					d.placeCue(cues, i, d.MeasureCue(c), nil)
				}
			}
		})
	}
}

func BenchmarkFixedSequence(b *testing.B) {
	for _, mode := range []string{"Top", "Alternating", "VariableWidth"} {
		b.Run(mode, func(b *testing.B) {
			items := fixedSequence(4200)
			for i := 128; i < len(items); i++ {
				switch mode {
				case "Alternating":
					if i%2 == 0 {
						items[i].position = Bottom
					}
					items[i].Height = float32(21 + i%5*5)
				case "VariableWidth":
					items[i].Width += float32(i%7) * 8
				}
			}
			d, cues := measuredOverlay(960, 540, items)
			b.ReportAllocs()
			for b.Loop() {
				d.placement.restart(cues, 0, true)
				for i, c := range cues {
					d.placeCue(cues, i, d.MeasureCue(c), nil)
				}
			}
		})
	}
}

// Sample outside the timed path. Sum the pairwise overlap clipped to the
// viewport. Count scrolling pairs whose left edges swap during coexistence.
// The separate Y comparison follows survivors across adjacent samples.
type placementQuality struct {
	area          float64
	passes, moved int
}

func qualityAt(d *Overlay, r ui.Rect) placementQuality {
	var q placementQuality
	for i := range d.Active {
		a := &d.Active[i]
		x := a.left(d.Last, r.W, a.Style.Position)
		for j := 0; j < i; j++ {
			b := &d.Active[j]
			h := min(r.H, a.Y+a.Height, b.Y+b.Height) - max(float32(0), a.Y, b.Y)
			if h <= 0 {
				continue
			}
			y := b.left(d.Last, r.W, b.Style.Position)
			q.area += float64(h * max(0, min(r.W, x+a.Width, y+b.Width)-max(float32(0), x, y)))
			if a.Style.Position == Scroll && b.Style.Position == Scroll && a.Start > b.Start {
				end := min(a.End, b.End)
				if a.X(end, r.W) < b.X(end, r.W) {
					q.passes++
				}
			}
		}
	}
	return q
}

// Both lists are in entrance order, with the same source throughout.
func verticalChanges(prev, next []Label) int {
	moved := 0
	for _, l := range next {
		for len(prev) > 0 && prev[0].Index < l.Index {
			prev = prev[1:]
		}
		if len(prev) > 0 && prev[0].Index == l.Index && prev[0].Y != l.Y {
			moved++
		}
	}
	return moved
}
