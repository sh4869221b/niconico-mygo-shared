package danmaku

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestStableExpiry(t *testing.T) {
	for _, expire := range []int{-1, 0, 3, 6, 7} {
		var d Overlay
		cs := make([]Cue, 7)
		for i := range cs {
			pos := Scroll
			if i == expire || expire == len(cs) {
				pos = Top
			}
			cs[i] = movieCue(pos, 0)
			cs[i].Row = uint16(i)
			cs[i].Body = fmt.Sprint(i)
		}
		r := ui.Rect{W: 640, H: 360}
		ms := int64(1000)
		rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cs, ms, nil) }, ui.RecorderOptions{Width: 640, Height: 360})
		rec.Frame(0)
		old := slices.Clone(d.Layouts)
		ms = FixedLifetime
		rec.Frame(time.Second)
		k := 0
		for i, c := range cs {
			if c.End <= ms {
				continue
			}
			if d.Active[k].Index != i || d.Layouts[k] != old[i] || d.nextExpiry != ScrollLifetime {
				t.Fatal(expire, i, k)
			}
			k++
		}
		if len(d.Active) != k || len(d.Layouts) != k {
			t.Fatal(expire, k)
		}
		for i := k; i < len(cs); i++ {
			if d.Active[:len(cs)][i] != (Label{}) || d.Layouts[:len(cs)][i] != (ui.LabelLayout{}) {
				t.Fatal("retained expired slot", expire, i)
			}
		}
		rec.Close()
	}
}

// Restore just the expired end time between iterations. Identical live
// elements let the benchmark avoid charging the scan for a full input copy.
func BenchmarkExpiry(b *testing.B) {
	for _, n := range []int{50, 500, 1000, 3000} {
		for _, at := range []int{0, n / 2, n - 1} {
			b.Run(fmt.Sprint(n, "/", at), func(b *testing.B) {
				d := Overlay{Width: 640, Height: 360, Active: make([]Label, n), Layouts: make([]ui.LabelLayout, n)}
				for i := range d.Active {
					d.Active[i].End = 4000
				}
				r := ui.Rect{W: 640, H: 360}
				b.ReportAllocs()
				for b.Loop() {
					d.Active = d.Active[:n]
					d.Layouts = d.Layouts[:n]
					d.Active[n-1].End = 4000
					d.Active[at].End = 3000
					d.nextExpiry = 3000
					d.advance(r, nil, 3000, nil)
				}
			})
		}
	}
}
