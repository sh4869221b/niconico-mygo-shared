package text

import (
	"reflect"
	"testing"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)

func TestCachedLabelUsesSamePlacementAndClip(t *testing.T) {
	s := New()
	s.engine()
	s.EnableGlyphHints()
	s.frame = 9
	f := &Font{Size: 24}
	s.subpixel = true
	s.places[placeKey{f, 256, true}] = placement{n: 4, round: true}
	line := Line{Baseline: 17, Glyphs: []Glyph{
		{Font: f, X: -20, ID: 4, Advance: 1, Size: 10},
		{Font: f, X: 1.95, ID: 5, Y: 17},
		{Font: f, X: 5.2, ID: 6, Y: 18.2},
		{Font: f, X: 10.9, ID: 7, Y: 17},
		{Font: f, X: 15.2, ID: 8, Y: 17},
	}}
	for i, phase := range []uint8{0, 1, 0} {
		key := glyphKey{font: f, id: uint32(i + 5), scale: 256, subX: phase, subpixel: true, stroke: 32}
		s.glyphs[key] = &atlasEntry{GlyphImage: GlyphImage{OK: true, Left: -2, W: 3, H: 4}}
		if i < 2 {
			key.stroke = 0
			s.glyphs[key] = &atlasEntry{GlyphImage: GlyphImage{OK: true, Left: 0, W: 1, H: 2, Subpixel: true}}
		}
	}
	box := scene.Rect{Y: 2.5}
	clip := scene.Rect{W: 10, H: 30}
	var buf [4]LabelGlyph
	lookup := func(n int) []LabelGlyph {
		out, _ := s.CachedLabel(buf[:n], &line, box, clip, 1, 2, 0, true)
		return out
	}
	if lookup(2) != nil {
		t.Fatal("short scratch returned an incomplete label")
	}
	buf[2].Fill.OK = true
	got := lookup(len(buf))
	if len(got) != 3 || got[0].Index != 1 || got[1].Index != 2 || got[2].Index != 3 || !got[2].Stroke.OK || got[2].Fill.OK {
		t.Fatal("unexpected clipped label", got)
	}
	for i := 0; i < 2; i++ {
		g := line.Glyphs[got[i].Index]
		wantFill := s.Glyph(f, g.ID, 1, g.X, 0, true)
		wantStroke := s.StrokeGlyph(f, g.ID, 1, g.X, 0, true, 2)
		if got[i].Pen != g.X || got[i].Baseline != s.Baseline(box.Y+g.Y) || got[i].Fill != wantFill || got[i].Stroke != wantStroke {
			t.Fatalf("different placement for %d: %+v", i, got[i])
		}
	}
	for _, e := range s.glyphs {
		if e.used != s.frame {
			t.Fatal("a visible glyph could be evicted")
		}
	}
	line.Glyphs[1].ID = 9
	if lookup(len(buf)) != nil {
		t.Fatal("a miss must use the original painter")
	}
}

func TestCachedLabelSkipsOnlyEmptyImages(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	s.engine()
	s.frame = 5
	f := &Font{Size: 12}
	s.places[placeKey{f, 256, false}] = placement{n: 1}
	image := func(id uint32, stroke uint16, ok bool) {
		key := glyphKey{font: f, id: id, scale: 256, stroke: stroke}
		s.glyphs[key] = &atlasEntry{GlyphImage: GlyphImage{OK: ok}}
	}
	// Fill without an outline, a long empty run, then a clipped
	// outline whose fill is outside the clip and has not been cached.
	image(1, 0, true)
	image(1, 32, false)
	image(2, 0, false)
	image(2, 32, false)
	image(3, 32, true)
	line := Line{Glyphs: []Glyph{{Font: f, ID: 1}}}
	for i := range 80 {
		line.Glyphs = append(line.Glyphs, Glyph{Font: f, ID: 2, X: float32(i + 1)})
	}
	line.Glyphs = append(line.Glyphs, Glyph{Font: f, ID: 3, X: 82})
	var dst [2]LabelGlyph
	lookup := func() []LabelGlyph {
		got, _ := s.CachedLabel(dst[:], &line, scene.Rect{}, scene.Rect{W: 81, H: 16}, 1, 2, 0, false)
		return got
	}
	got := lookup()
	if len(got) != 2 || got[0].Index != 0 || got[0].Stroke.OK || !got[0].Fill.OK ||
		got[1].Index != 81 || !got[1].Stroke.OK || got[1].Fill.OK || got[1].Pen != 82 {
		t.Fatalf("visible passes or positions changed: %+v", got)
	}
	for key, entry := range s.glyphs {
		if entry.used != s.frame {
			t.Fatalf("unused cache entry %+v", key)
		}
	}
	// Missing images still need the normal painter. A third visible
	// glyph must still exhaust the scratch space.
	line.Glyphs[20].ID = 4
	image(4, 32, false)
	if lookup() != nil {
		t.Fatal("a missing fill was treated as empty")
	}
	image(4, 0, true)
	if lookup() != nil {
		t.Fatal("an extra visible fill fit in a full buffer")
	}
}

func TestCenteredLabelFromExtent(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	for _, content := range []string{
		"日本語の字幕 ABCxyz ！", "二行目を\n　中央に配置",
		"a\tb👨‍👦\r\n続き", "a\n\n123", "a e\u0301\n1234567", "abc مرحبا 42",
		"abc\u00a0", "x\u00ady", "a\u2028b", "가나다", "x\r",
		"שלום", " مرحبا\n123", "trailing space \n末尾", "空白　", "x\t",
		"abc \r\ndef", "a \u2028b", "a\u2029 b", "ABC\vD",
	} {
		for _, size := range []float32{12, 37.25, 72.5} {
			q := Params{Text: content, Style: Style{Family: "Arial", Lang: "ja", Size: size, Weight: 700, LineHeight: 1.15}, KeepSpaces: true}
			measured := s.Layout(q)
			original := s.Shape(q)
			for _, width := range []float32{measured.Width + 0.5, 219.375, 7.5} {
				p := Params{Text: content, Style: q.Style, Width: width, NoWrap: true, Align: Center}
				want := s.Shape(p)
				got := s.CenterLabel(measured, content, q.Style, width)
				if got == nil {
					if content == "日本語の字幕 ABCxyz ！" || content == "二行目を\n　中央に配置" {
						t.Fatalf("could not reuse %q at width %.2f and size %.2f", content, width, size)
					}
					got = s.Layout(p)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("different centered layout for %q, width %.2f, size %.2f", content, width, size)
				}
				if s.Layout(p) != got {
					t.Fatalf("centered layout not cached for %q", content)
				}
			}
			if !reflect.DeepEqual(measured, original) {
				t.Fatalf("modified measurement %q", content)
			}
		}
	}
}

func TestCenterLabelUsesWarmMeasureAndRejectsStaleLayout(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	style := Style{Family: "Arial", Size: 24}
	m := s.Layout(Params{Text: "abc", Style: style, KeepSpaces: true})
	if s.CenterLabel(m, "xyz", style, 100) != nil || s.CenterLabel(m, "abc", style, m.Width) != nil {
		t.Fatal("reused an unrelated layout or skipped necessary alignment")
	}
	got := s.CenterLabel(nil, "abc", style, 100.25)
	if got == nil || got != s.Layout(Params{Text: "abc", Style: style, Width: 100.25, NoWrap: true, Align: Center}) {
		t.Fatal("did not reuse a prepared layout")
	}
}

// A fallback font can share a size and glyph ID with the previous
// font but use a different shade, even within one line.
func TestCachedLabelRefreshesFontAndShade(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	s.engine()
	s.EnableGlyphHints()
	plain := &Font{Size: 24}
	shaded := &Font{Size: 24, shaded: true}
	thick := &Font{Size: 24, thickens: true}
	s.subpixel = true
	line := Line{}
	for i, f := range []*Font{plain, plain, shaded, thick, plain} {
		s.places[placeKey{f, 320, true}] = placement{n: 4, round: true}
		// The first and last glyphs use the same subpixel phase.
		line.Glyphs = append(line.Glyphs, Glyph{Font: f, X: float32(i + 1), ID: 42})
	}
	for i, shade := range []Shade{0, 0, Shades - 1, Thick} {
		key := glyphKey{font: line.Glyphs[i].Font, id: 42, scale: 320,
			subX: uint8((i + 1) % 4), subpixel: true, shade: shade, stroke: 40}
		s.glyphs[key] = &atlasEntry{GlyphImage: GlyphImage{X: uint16(i + 10), OK: true}}
		key.stroke = 0
		s.glyphs[key] = &atlasEntry{GlyphImage: GlyphImage{X: uint16(i + 20), OK: true}}
	}
	var buf [5]LabelGlyph
	lookup := func() []LabelGlyph {
		out, _ := s.CachedLabel(buf[:], &line, scene.Rect{}, scene.Rect{W: 40, H: 20}, 1.25, 2, Thick, true)
		return out
	}
	for range 2 {
		got := lookup()
		if len(got) != len(buf) {
			t.Fatalf("got %d glyphs, want %d", len(got), len(buf))
		}
		for i, g := range got {
			if g.Stroke.X != uint16(i%4+10) || g.Fill.X != uint16(i%4+20) {
				t.Fatalf("wrong glyph images at %d: %+v", i, g)
			}
		}
	}
	line.Glyphs[1].Font = nil
	if lookup() != nil {
		t.Fatal("a missing font must still fall back")
	}
}

func TestCachedLabelHonorsFailedPassUntilRepaint(t *testing.T) {
	for _, full := range []string{"stroke", "fill", "both"} {
		t.Run(full, func(t *testing.T) {
			s := New()
			defer s.CloseEngine()
			eng := &retryEngine{engine: s.engine()}
			s.eng, s.subpixel, s.frame = eng, true, 8
			s.EnableGlyphHints()
			s.MaskAtlas = scene.NewAtlas(1, 16, 16)
			s.ColorAtlas = scene.NewAtlas(4, 16, 16)
			block := func(a *scene.Atlas) {
				if _, _, ok := a.Alloc(15, 15); !ok {
					t.Fatal("could not fill atlas")
				}
			}
			if full != "fill" {
				block(s.MaskAtlas)
			}
			if full != "stroke" {
				block(s.ColorAtlas)
			}
			f := &Font{Size: 14}
			s.places[placeKey{f, 256, true}] = placement{n: 4, round: true}
			line := Line{Glyphs: []Glyph{{Font: f, ID: 3, X: 1.25}}}
			var buf [1]LabelGlyph
			lookup := func() []LabelGlyph {
				got, _ := s.CachedLabel(buf[:], &line, scene.Rect{}, scene.Rect{W: 32}, 1, 2, 0, true)
				return got
			}
			if lookup() != nil {
				t.Fatal("first miss bypassed the painter")
			}
			stroke := s.StrokeGlyph(f, 3, 1, 1.25, 0, true, 2)
			if lookup() != nil {
				t.Fatal("unseen fill treated as omitted")
			}
			fill := s.Glyph(f, 3, 1, 1.25, 0, true)
			if !s.Full() || stroke.OK != (full == "fill") || fill.OK != (full == "stroke") {
				t.Fatal("unexpected atlas pressure", stroke, fill)
			}
			for _, e := range s.glyphs {
				e.used = s.frame - 1
			}
			failed, calls, want := s.failed, eng.calls, s.want
			for range 2 {
				got := lookup()
				if got == nil {
					t.Fatal("repeated label fell back to the painter")
				}
				if full == "both" {
					if len(got) != 0 {
						t.Fatal("drew a missing pair")
					}
				} else if len(got) != 1 || got[0].Stroke != stroke || got[0].Fill != fill {
					t.Fatal("repeated label lost a visible pass", got)
				}
			}
			if !s.Full() || s.want != want || s.failed != failed || eng.calls != calls {
				t.Fatal("changed retry or rasterization count")
			}
			for _, e := range s.glyphs {
				if e.used != s.frame {
					t.Fatal("live glyph not retained")
				}
			}
			line.Glyphs[0].X = 1.5
			if lookup() != nil {
				t.Fatal("omission applied to a different fractional position")
			}
			line.Glyphs[0].X = 1.25
			s.MakeRoom()
			if s.Full() || lookup() != nil {
				t.Fatal("omission survived repacking")
			}
			if full == "fill" {
				// If room is still insufficient, leave recovery paints alone.
				block(s.ColorAtlas)
				if s.Glyph(f, 3, 1, 1.25, 0, true).OK || !s.Full() || lookup() != nil {
					t.Fatal("skipped fallback on the recovery pass")
				}
				s.MakeRoom()
			}
			stroke = s.StrokeGlyph(f, 3, 1, 1.25, 0, true, 2)
			fill = s.Glyph(f, 3, 1, 1.25, 0, true)
			got := lookup()
			if len(got) != 1 || !stroke.OK || !fill.OK || got[0].Stroke != stroke || got[0].Fill != fill {
				t.Fatal("retry did not restore both passes", got)
			}
		})
	}
}

func TestCachedLabelPlacementAcrossFontRuns(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	s.engine()
	s.EnableGlyphHints()
	s.subpixel = true
	// Identical font sizes, glyph IDs and shades force hint collisions.
	// Vary the grid and rounding rule, including DirectWrite's six phases.
	var line Line
	for i, grid := range []placement{{1, true}, {2, true}, {4, true}, {6, true}, {8, true}, {4, false}} {
		f := &Font{Size: 24}
		s.places[placeKey{f, 256, true}] = grid
		for q := range grid.n {
			k := glyphKey{font: f, id: 42, scale: 256, subX: uint8(q), subpixel: true, stroke: 32}
			image := GlyphImage{OK: true, X: uint16(100*i + q), Left: -1}
			s.glyphs[k] = &atlasEntry{GlyphImage: image}
			k.stroke = 0
			image.X += 10
			s.glyphs[k] = &atlasEntry{GlyphImage: image}
		}
		for _, x := range []float32{-1.125, -0.0625, 0, 0.1875, 0.5, 1.9375} {
			line.Glyphs = append(line.Glyphs, Glyph{Font: f, ID: 42, X: x})
		}
	}
	buf := make([]LabelGlyph, len(line.Glyphs))
	for range 2 {
		got, _ := s.CachedLabel(buf, &line, scene.Rect{}, scene.Rect{X: -4, W: 8, H: 32}, 1, 2, 0, true)
		if len(got) != len(buf) {
			t.Fatal("unexpected fallback")
		}
		for i, g := range line.Glyphs {
			if got[i].Stroke != s.StrokeGlyph(g.Font, g.ID, 1, g.X, 0, true, 2) ||
				got[i].Fill != s.Glyph(g.Font, g.ID, 1, g.X, 0, true) {
				t.Fatalf("different placement at glyph %d: %+v", i, got[i])
			}
		}
	}
}

func TestCachedLabelHintStyle(t *testing.T) {
	styles := map[uint64]bool{}
	for _, scale := range []uint32{256, 257, 0x80000100} {
		for _, stroke := range []uint16{1, 257, 65535} {
			for _, shade := range []Shade{0, 1, Thick, Flat} {
				for _, subpixel := range []bool{false, true} {
					k := glyphKey{scale: scale, stroke: stroke, shade: shade, subpixel: subpixel}
					style := k.labelStyle()
					if styles[style] {
						t.Fatalf("style collision for %+v", k)
					}
					styles[style] = true
				}
			}
		}
	}
}

// Isolate warm hits from the host's native shaper. Phase counts follow
// the single-position and fractional-position engines.
func BenchmarkCachedLabelPhases(b *testing.B) {
	for _, tc := range []struct {
		name         string
		phases, span int
	}{
		{"Whole", 1, 64}, {"Quarter", 4, 64}, {"Eighth", 8, 64}, {"Fallback", 4, 2},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := New()
			defer s.CloseEngine()
			s.engine()
			s.EnableGlyphHints()
			fs := [2]*Font{{Size: 24}, {Size: 25}}
			for _, f := range fs {
				s.places[placeKey{f, 256, false}] = placement{n: tc.phases, round: true}
				for j := range 12 {
					for q := range tc.phases {
						k := glyphKey{font: f, id: uint32(j), scale: 256, subX: uint8(q), stroke: 32}
						s.glyphs[k] = &atlasEntry{GlyphImage: GlyphImage{OK: true, W: 13, H: 18}}
						k.stroke = 0
						s.glyphs[k] = &atlasEntry{GlyphImage: GlyphImage{OK: true, W: 11, H: 16}}
					}
				}
			}
			var dst [32]LabelGlyph
			l := Line{Baseline: 18}
			for i := range dst {
				l.Glyphs = append(l.Glyphs, Glyph{Font: fs[(i/tc.span)%2], ID: uint32(i % 12), X: float32(i) * 12.25, Y: 18, Advance: 12, Size: 24})
			}
			clip := scene.Rect{W: 960, H: 540}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				out, _ := s.CachedLabel(dst[:], &l, scene.Rect{X: float32(i%32) * 0.125}, clip, 1, 2, 0, false)
				if len(out) != len(dst) {
					b.Fatal("missed cached glyph")
				}
				i++
			}
		})
	}
}
