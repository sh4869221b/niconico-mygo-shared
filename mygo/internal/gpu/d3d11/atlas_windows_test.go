package d3d11

import (
	"bytes"
	"image"
	"runtime"
	"testing"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)

func TestAtlasReplacementAndRepack(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const w, h = 48, 32
	f, err := NewFrames(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()

	// The left glyph samples a mask, the right one a color texture.
	white := scene.Color{R: 255, G: 255, B: 255, A: 255}
	s := &scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255},
		Ops: []scene.Op{{Kind: scene.OpGlyphs, End: 2}},
		Glyphs: []scene.Glyph{
			{X: 4, Y: 4, W: 12, H: 12, UW: 12, VH: 12, Color: white},
			{X: 24, Y: 4, W: 12, H: 12, UW: 12, VH: 12, Color: white, Colored: true},
		},
	}
	put := func(a *scene.Atlas, v byte) {
		p := make([]byte, 12*12*a.BPP)
		for i := 0; i < len(p); i += a.BPP {
			p[i] = v
			if a.BPP == 4 {
				p[i+1], p[i+3] = 255-v, 255
			}
		}
		a.Put(0, 0, 12, 12, p, 12*a.BPP)
	}
	atlas := func(bpp, side int, v byte) *scene.Atlas {
		a := scene.NewAtlas(bpp, side, side)
		put(a, v)
		return a
	}
	draw := func(mask, color *scene.Atlas) []byte {
		t.Helper()
		s.MaskAtlas, s.ColorAtlas = mask, color
		if err := f.Draw(s); err != nil {
			t.Fatal(err)
		}
		p := make([]byte, w*h*4)
		if err := f.Read(p, w, h); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// Establish both reference images with different-sized textures.
	black := draw(atlas(1, 32, 0), atlas(4, 32, 0))
	whiteRed := draw(atlas(1, 64, 255), atlas(4, 64, 255))
	for _, x := range []int{10, 30} {
		i := (10*w + x) * 4
		if bytes.Equal(black[i:i+4], whiteRed[i:i+4]) {
			t.Fatal("indistinguishable reference glyph at", x)
		}
	}
	m, c := atlas(1, 64, 0), atlas(4, 64, 0)
	if !bytes.Equal(draw(m, c), black) {
		t.Fatal("old pixels after replacing both atlases with matching counters")
	}
	m.Reset()
	c.Reset()
	for _, a := range []*scene.Atlas{m, c} {
		if _, _, ok := a.Alloc(12, 12); !ok {
			t.Fatal("cannot allocate test tile")
		}
	}
	put(m, 255)
	put(c, 255)
	if !bytes.Equal(draw(m, c), whiteRed) {
		t.Fatal("stale pixels after resetting in place")
	}
	for _, a := range []*scene.Atlas{m, c} {
		put(a, 0)
		if _, ok := a.Repack([]image.Rectangle{image.Rect(0, 0, 12, 12)}); !ok {
			t.Fatal("cannot repack test tile")
		}
	}
	if !bytes.Equal(draw(m, c), black) {
		t.Fatal("stale pixels after repacking at the same size")
	}
	put(m, 255)
	put(c, 255)
	if !bytes.Equal(draw(m, c), whiteRed) {
		t.Fatal("incremental update after repack")
	}
	if !bytes.Equal(draw(atlas(1, 64, 0), atlas(4, 64, 0)), black) {
		t.Fatal("new atlas with a lower version")
	}
}
