package ui

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/text"
)

func TestLabelLayoutSurvivesEvictionAndChecksParams(t *testing.T) {
	for _, input := range []string{"moving", "padded　 ", "שלום"} {
		t.Run(input, func(t *testing.T) {
			var held LabelLayout
			content := input
			width := float32(160)
			dir := LeftToRight
			font := Font{Family: "Arial", Size: 18}
			rec := NewRecorder(func(c *Context) {
				labels := c.TextLabels()
				labels.dir = dir
				if held.system == nil {
					held = labels.NewLayout()
					held.Extent(content, font, 0, false)
				}
				Box(c).Fill().Draw(func(p *Painter, r Rect) {
					group := labels.Painter(p)
					r.W = width
					group.Draw(&held, r, content, font, RGB(255, 0, 0), NewTextStroke(2, RGB(0, 0, 0)), false)
				})
			}, RecorderOptions{Width: 160, Height: 48})
			defer rec.Close()
			rec.Frame(0)
			s, first := held.system, held.layout
			if first == nil {
				t.Fatal("missing label layout")
			}
			// Evict the measured text from the shared cache, as happens during
			// a burst of many different comments on a single frame.
			for i := range 4200 {
				s.Layout(extentParams(strconv.Itoa(i), font, 0, false))
			}
			made := s.LayoutsMade()
			rec.Frame(time.Second / 60)
			if held.layout != first || s.LayoutsMade() != made {
				t.Fatal("reshaped an unchanged active label after eviction")
			}
			if first.Params.NoWrap {
				width = 119.25
				rec.Frame(2 * time.Second / 60)
				if held.layout == first || held.layout.Params.Width != width {
					t.Fatal("stale alignment after resizing")
				}
				dir = RightToLeft
				rec.Frame(3 * time.Second / 60)
				if !held.layout.Params.RTL {
					t.Fatal("did not apply view direction")
				}
				dir = LeftToRight
			}
			content = "new"
			rec.Frame(4 * time.Second / 60)
			if held.layout == first || held.layout.Params.Text != content || held.layout.Params.RTL {
				t.Fatal("reused a layout for different text")
			}
			before := held
			s.Forget()
			if s.Generation() != before.gen {
				rec.Frame(5 * time.Second / 60)
				if held.layout == before.layout || held.gen != s.Generation() {
					t.Fatal("reused glyphs from a forgotten font")
				}
			}
		})
	}
}

func TestLabelPainterKeepsOrderAcrossClipsAndOtherPaints(t *testing.T) {
	dirty := false
	rec := NewRecorder(func(c *Context) {
		labels := c.TextLabels()
		Box(c).Fill().Draw(func(p *Painter, r Rect) {
			if dirty {
				// The spare capacity may hold any previous scene's data.
				p.s.Glyphs = slices.Grow(p.s.Glyphs, 16)
				spare := p.s.Glyphs[len(p.s.Glyphs):][:16]
				for i := range spare {
					spare[i] = scene.Glyph{
						Transform: scene.Affine{Set: true, X: 7, Behind: true},
						Wide:      33, Colored: true, Subpixel: true, Thin: true,
					}
				}
			}
			group := labels.Painter(p)
			draw := func(x float32) {
				group.Draw(nil, Rect{X: x, W: 30, H: 40}, "A", Font{Family: "Arial", Size: 18},
					RGB(255, 0, 0), NewTextStroke(2, RGB(0, 0, 0)), false)
			}
			draw(1)
			draw(21)
			p.Fill(Rect{X: 10, W: 20, H: 20}, RGB(0, 255, 0), 0)
			draw(41)
			p.Clip(Rect{X: 60, W: 50, H: r.H}, 0, func() {
				draw(61)
				draw(81)
			})
			draw(101)
			group = labels.Painter(p)
			draw(121)
		})
	}, RecorderOptions{Width: 160, Height: 48})
	defer rec.Close()
	rec.Frame(0) // the first lookup may miss and use ordinary text painting
	s := rec.Frame(time.Second / 60)
	if len(s.Glyphs) == 0 {
		t.Skip("no system font")
	}
	var counts []int32
	var next int32
	for _, op := range s.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		if op.Start != next {
			t.Fatalf("nonconsecutive glyphs at %d, want %d", op.Start, next)
		}
		counts = append(counts, op.End-op.Start)
		next = op.End
	}
	if !slices.Equal(counts, []int32{4, 2, 4, 2, 2}) || int(next) != len(s.Glyphs) {
		t.Fatalf("stroke and fill groups %v for %d glyphs", counts, len(s.Glyphs))
	}
	for i, g := range s.Glyphs {
		if g.Color.R != uint8(i%2)*255 {
			t.Fatal("stroke and fill order changed")
		}
	}
	want := slices.Clone(s.Glyphs)
	dirty = true
	if got := rec.Frame(2 * time.Second / 60); !slices.Equal(got.Glyphs, want) {
		t.Fatal("a previous scene affected label glyphs")
	}
}

func TestLongLabelPainter(t *testing.T) {
	for _, n := range []int{15, 64, 65, 128, 255, 256, 257} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			content := strings.Repeat("W", n)
			// Each line end counts the visible glyphs on all previous lines too.
			if n >= 255 {
				content = content[:127] + "\n" + content[127:]
			}
			font := Font{Family: "Arial", Size: 12}
			fill, stroke := RGB(20, 45, 250), NewTextStroke(1, RGB(4, 2, 0))
			cached, hit := false, false
			rec := NewRecorder(func(c *Context) {
				labels := c.TextLabels()
				Box(c).Fill().Draw(func(p *Painter, r Rect) {
					l := p.rt.text.Layout(text.Params{Text: content, Style: font.style(), KeepSpaces: true})
					group := labels.Painter(p)
					if cached {
						hit = group.paintCachedLabel(l, r, fill, stroke)
					}
					if !hit {
						p.textForeground(l, r.X, r.Y, fill, textStyle{size: font.Size, strokeWidth: stroke.width, strokeColor: stroke.color}, nil)
					}
				})
			}, RecorderOptions{Width: 6000, Height: 80})
			defer rec.Close()
			want := slices.Clone(rec.Frame(0).Glyphs)
			if len(want) == 0 {
				t.Skip("no system font")
			}
			cached = true
			got := rec.Frame(time.Second / 60)
			if hit != (n <= 255) {
				t.Fatalf("cached %t at %d glyphs, scene %d", hit, n, len(got.Glyphs))
			}
			if !slices.Equal(got.Glyphs, want) {
				t.Fatal("glyph order or placement changed")
			}
		})
	}
}
