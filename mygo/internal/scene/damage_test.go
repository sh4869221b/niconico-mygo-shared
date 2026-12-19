package scene

import "testing"

func TestDamageTracksGlyphTransforms(t *testing.T) {
	s := Scene{Width: 320, Height: 180, Glyphs: make([]Glyph, 5)}
	for i := range s.Glyphs {
		s.Glyphs[i] = Glyph{X: float32(20 + i*14), Y: 20, UW: 12, VH: 16}
	}
	// A transformed glyph outside the operation's range must not
	// change how either enclosing clip is drawn.
	s.Glyphs[0].Transform, s.Glyphs[4].Transform = Scaling(2, 1), Rotation(5)
	s.Ops = []Op{
		{Kind: OpPushClip, Rect: Rect{W: 260, H: 140}},
		{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 240, H: 120}},
		{Kind: OpGlyphs, Start: 1, End: 4},
		{Kind: OpPopClip}, {Kind: OpPopClip},
	}
	s.Effects = []EffectOp{{Glyphs: [2]int32{1, 4}}}
	var d Differ
	var previous bool
	for _, tc := range []struct {
		name      string
		op, glyph Affine
		want      bool
	}{
		{"plain", Affine{}, Affine{}, false},
		{"last glyph scaled", Affine{}, Scaling(2, 1), true},
		{"both translated", Translation(1, 2), Translation(0.5, 1), false},
		{"operation rotated", Rotation(-3), Affine{}, true},
		{"transforms cancel", Scaling(2, 1), Scaling(0.5, 1), true},
		{"back to plain", Affine{}, Affine{}, false},
	} {
		op := &s.Ops[2]
		op.Transform, s.Glyphs[3].Transform = tc.op, tc.glyph
		damage, known := d.Diff(&s)
		if Reshaped(&s, op) != tc.want || d.encloses2[0] != tc.want || d.encloses2[1] != tc.want {
			t.Fatalf("%s: clip modes %v, want %v", tc.name, d.encloses2, tc.want)
		}
		if known && previous != tc.want && (len(damage) != 1 || !d.Bounds()[0].In(damage[0])) {
			t.Fatalf("%s: damage %v does not include outer clip", tc.name, damage)
		}
		d.Remember(&s)
		previous = tc.want
	}
	// Effects still use Reshaped's mask range.
	s.Ops[2] = Op{Kind: OpEffect, Rect: Rect{W: 100, H: 40}}
	for _, m := range []Affine{Translation(0.5, 0), Scaling(1, 0.5)} {
		s.Glyphs[2].Transform = m
		d.Diff(&s)
		if d.encloses2[0] != (m.D != 1) {
			t.Fatalf("effect with %v: %v", m, d.encloses2)
		}
	}
}

func BenchmarkMovingGlyphDamage(b *testing.B) {
	s := Scene{Width: 1280, Height: 720, Glyphs: make([]Glyph, 9728)}
	s.Ops = []Op{
		{Kind: OpPushClip, Rect: Rect{W: 960, H: 540}},
		{Kind: OpGlyphs, End: int32(len(s.Glyphs))},
		{Kind: OpPopClip},
	}
	for i := range s.Glyphs {
		s.Glyphs[i] = Glyph{X: float32(i % 920), Y: float32(i % 500), UW: 20, VH: 24}
	}
	var d Differ
	d.Diff(&s)
	d.Remember(&s)
	s.Glyphs[0].X++
	b.ReportAllocs()
	for b.Loop() {
		d.Diff(&s)
	}
}
