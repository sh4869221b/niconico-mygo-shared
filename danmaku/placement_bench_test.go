package danmaku

import "testing"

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
