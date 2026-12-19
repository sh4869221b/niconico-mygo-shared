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

func BenchmarkMovingGlyphDamage(b *testing.B) { benchmarkGlyphDamage(b, 0) }
func BenchmarkFixedGlyphDamage(b *testing.B)  { benchmarkGlyphDamage(b, -1) }
func BenchmarkLastGlyphDamage(b *testing.B)   { benchmarkGlyphDamage(b, 9727) }

func benchmarkGlyphDamage(b *testing.B, changed int) {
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
	if changed >= 0 {
		s.Glyphs[changed].X++
	}
	b.ReportAllocs()
	for b.Loop() {
		d.Diff(&s)
	}
}

// A changed operation may keep its slot, or move because another
// operation was inserted before it. Pipeline damage depends on Match.
func TestDamagePairsGlyphOperations(t *testing.T) {
	s := Scene{Width: 400, Height: 120}
	s.Glyphs = []Glyph{
		{X: 20, Y: 14, UW: 12, VH: 16},
		{X: 100, Y: 14, UW: 12, VH: 16},
		{X: 116, Y: 14, UW: 12, VH: 16},
		{X: 200, Y: 14, UW: 12, VH: 16},
		{X: 300, Y: 14, UW: 12, VH: 16},
	}
	s.Ops = []Op{
		{Kind: OpGlyphs, End: 1},
		{Kind: OpGlyphs, Start: 1, End: 3},
		{Kind: OpGlyphs, Start: 3, End: 4},
	}
	var d Differ
	d.Diff(&s)
	d.Remember(&s)
	check := func(name string, changed int, want ...int) {
		t.Helper()
		damage, known := d.Diff(&s)
		if !known || len(s.Ops) != len(want) {
			t.Fatalf("%s: missing frame", name)
		}
		for i, old := range want {
			k, ok := d.Match(i)
			if ok != (old >= 0) || ok && k != old {
				t.Fatalf("%s: match %d = %d,%v, want %d", name, i, k, ok, old)
			}
		}
		if changed < 0 {
			if len(damage) != 0 {
				t.Fatalf("%s: unexpected damage %v", name, damage)
			}
		} else {
			if len(damage) != 1 || !d.Bounds()[changed].In(damage[0]) {
				t.Fatalf("%s: damage %v, want operation %d", name, damage, changed)
			}
			for i, r := range d.Bounds() {
				if i != changed && damage[0].Overlaps(r) {
					t.Fatalf("%s: unnecessary damage to %d", name, i)
				}
			}
		}
		d.Remember(&s)
	}
	check("unchanged", -1, 0, 1, 2)
	s.Glyphs[2].X++
	check("last glyph changed", 1, 0, 1, 2)
	last := s.Ops[2]
	s.Ops = append(s.Ops[:2], Op{Kind: OpGlyphs, Start: 4, End: 5}, last)
	check("insert", 2, 0, 1, -1, 2)
	s.Glyphs[0].Y++
	check("first after insertion", 0, 0, 1, 2, 3)
	s.Glyphs[3].X--
	check("last", 3, 0, 1, 2, 3)
	check("settled", -1, 0, 1, 2, 3)
	s.Ops = append(s.Ops[:2], last)
	damage, ok := d.Diff(&s)
	k, matched := d.Match(2)
	if !ok || len(damage) != 1 || !d.bounds[2].In(damage[0]) || !matched || k != 3 {
		t.Fatalf("removed: damage %v, suffix %d,%v", damage, k, matched)
	}
}

func TestGlyphDamageWideColors(t *testing.T) {
	for _, wide := range []bool{false, true} {
		color := WideColors{Set: WideColor, Color: [4]float32{1.25, 0, 0, 1}}
		s := Scene{Width: 64, Height: 48, Wide: []WideColors{color, color},
			Ops:    []Op{{Kind: OpGlyphs, End: 1}},
			Glyphs: []Glyph{{X: 10, Y: 20, UW: 8, VH: 12, Wide: 1}}}
		d := Differ{Wide: wide}
		d.Diff(&s)
		d.Remember(&s)
		s.Glyphs[0].Wide = 2
		if damage, ok := d.Diff(&s); !ok || len(damage) != 0 {
			t.Fatalf("same color at new index: %v", damage)
		}
		d.Remember(&s)
		s.Wide[1].Color[0] = 1.5
		if damage, ok := d.Diff(&s); !ok || (len(damage) > 0) != wide {
			t.Fatalf("changed color, wide=%v: %v", wide, damage)
		}
	}
}
