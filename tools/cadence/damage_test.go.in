package raster

import (
	"bytes"
	"testing"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)

func TestGlyphDamageUsesSampledAtlas(t *testing.T) {
	for _, tc := range []struct {
		name              string
		colored, subpixel bool
	}{
		{"mask", false, false},
		{"color", true, false},
		{"subpixel", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The two atlases can have unrelated glyphs at the same UV.
			s := &scene.Scene{
				Width: 48, Height: 32, Clear: scene.Color{A: 255},
				MaskAtlas: scene.NewAtlas(1, 32, 32), ColorAtlas: scene.NewAtlas(4, 32, 32),
				Ops: []scene.Op{{Kind: scene.OpGlyphs, End: 1}},
				Glyphs: []scene.Glyph{{
					X: 8, Y: 10, W: 8, H: 8, U: 2, V: 3, UW: 8, VH: 8,
					Color:   scene.Color{R: 255, G: 255, B: 255, A: 255},
					Colored: tc.colored, Subpixel: tc.subpixel,
				}},
			}
			sampled, other := s.MaskAtlas, s.ColorAtlas
			if tc.colored || tc.subpixel {
				sampled, other = other, sampled
			}
			var r Renderer
			defer r.Release()
			r.Render(s)
			first := bytes.Clone(r.Image.Pix)
			put := func(a *scene.Atlas, x int) {
				a.Put(x, 3, 8, 8, bytes.Repeat([]byte{255}, 64*a.BPP), 8*a.BPP)
			}
			put(other, 2)
			if dirty := r.Render(s); len(dirty) != 0 {
				t.Errorf("redrew for an unrelated atlas: %v", dirty)
			}
			put(sampled, 18)
			if dirty := r.Render(s); len(dirty) != 0 {
				t.Errorf("redrew for a disjoint update: %v", dirty)
			}
			put(sampled, 2)
			r.Render(s)
			incremental := bytes.Clone(r.Image.Pix)
			r.Invalidate()
			r.Render(s)
			if bytes.Equal(first, r.Image.Pix) {
				t.Fatal("reference glyph did not change")
			}
			if !bytes.Equal(incremental, r.Image.Pix) {
				t.Fatal("incremental rendering missed changed glyph pixels")
			}
		})
	}
}
