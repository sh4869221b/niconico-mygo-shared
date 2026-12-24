package text

import (
	"math"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)

// LabelGlyph is a pair of cached glyph images and their device origin.
type LabelGlyph struct {
	Index         int
	Fill, Stroke  GlyphImage
	Pen, Baseline float32
}

// CachedLabel looks up both passes of an untransformed line together.
// It returns the visible glyphs in dst and whether to join overlapping
// fills. A nil slice asks the ordinary painter to handle the whole line:
// misses still allocate and retry in exactly the usual stroke/fill order.
func (s *System) CachedLabel(dst []LabelGlyph, line *Line, box, clip scene.Rect, scale, width float32, shade Shade, opaque bool) ([]LabelGlyph, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, y := box.X, box.Y
	left, right := clip.X, clip.X+clip.W
	glyphs := line.Glyphs
	out := dst[:0]
	subpixel := opaque && s.subpixel
	stroke := strokeKey(width * scale)
	eng := s.engine()
	base := eng.baseline((y + line.Baseline) * scale)
	// Scale and stroke apply to the line. A fallback font can change
	// the shade, even when the glyph ID and font size are identical.
	key := glyphKey{scale: uint32(scale*256 + 0.5), subpixel: subpixel, stroke: stroke}
	// After an allocation failed, glyph would return an empty image
	// for this key until MakeRoom. Use the same result on the first
	// pass only. Never put this placeholder in the atlas or its hints.
	var omitted atlasEntry
	// An adjacent run shares the placement grid and rendering options.
	// Quantize each pen separately, including a carry to the next pixel.
	var pl placement
	var k labelHintKey
	var seed uint32
	for i := range glyphs {
		g := &glyphs[i]
		pen := (x + g.X) * scale
		if g.Object || pen > (right+width)*scale || pen+(g.Advance+g.Size+width)*scale < left*scale {
			continue
		}
		if g.Font == nil {
			return nil, false
		}
		if key.font != g.Font {
			key.font = g.Font
			key.shade = g.Font.shadeFor(shade)
			pl = s.fontPlacement(g.Font, scale, subpixel)
			k = labelHintKey{font: g.Font, style: key.labelStyle()}
			seed = uint32(key.stroke)*17 + (math.Float32bits(g.Font.Size) >> 15)
		}
		q, _, carry := pl.at(pen)
		key.id = g.ID
		key.subX = uint8(q)
		k.glyph = uint64(g.ID)<<8 | uint64(key.subX)
		var edge, e *atlasEntry
		if hint, hit := s.glyphHints.probe(k, seed+g.ID*37+uint32(key.subX)*137); hit {
			edge, e = hint.edge, hint.fill
		} else {
			edge, e = s.fillLabelHint(key, k, hint)
		}
		if edge == nil {
			if _, out := s.outGlyphs[key]; !out || s.rooms != 0 {
				return nil, false
			}
			edge = &omitted
			// fillLabelHint stops at the first missing stroke.
			fillKey := key
			fillKey.stroke = 0
			e = s.glyphs[fillKey]
		}
		// A space can have cached entries for both passes but no pixels.
		// Keep those entries live without spending a scratch slot or
		// losing the pen position computed from the original layout.
		edge.used = s.frame
		// A stroke can still be visible outside the fill clip.
		clipFill := pen > right*scale || pen+(g.Advance+g.Size)*scale < left*scale
		if !clipFill {
			if e == nil {
				fillKey := key
				fillKey.stroke = 0
				if _, out := s.outGlyphs[fillKey]; !out || s.rooms != 0 {
					return nil, false
				}
				e = &omitted
			}
			e.used = s.frame
		}
		if !edge.OK && (clipFill || !e.OK) {
			continue
		}
		if len(out) == len(dst) {
			return nil, false
		}
		d := &dst[len(out)]
		out = dst[:len(out)+1]
		d.Index = i
		d.Pen = pen
		d.Baseline = base
		if g.Y != line.Baseline {
			d.Baseline = eng.baseline((y + g.Y) * scale)
		}
		d.Stroke = edge.GlyphImage
		d.Stroke.Left += carry
		if clipFill {
			d.Fill = GlyphImage{}
			continue
		}
		d.Fill = e.GlyphImage
		d.Fill.Left += carry
	}
	return out, eng.join()
}

// CenterLabel reuses an unwrapped measurement for a centered label in
// a left-to-right view. Return nil to request ordinary layout when
// trimming or a different paragraph direction could change the result.
func (s *System) CenterLabel(l *Layout, content string, style Style, width float32) *Layout {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	p := Params{Text: content, Style: style, Width: width, NoWrap: true, Align: Center}
	if c := s.layouts[p]; c != nil {
		s.useLayout(c)
		return &c.layout
	}
	want := Params{Text: content, Style: style, KeepSpaces: true}
	if l == nil || l.Params != want {
		prev := s.layouts[want]
		if prev == nil {
			return nil
		}
		l = &prev.layout
	}
	// realign only moves glyphs between different box widths.
	if width <= 0 || l.Width == width {
		return nil
	}
	for _, line := range l.Lines {
		if line.RTL || line.X != 0 || line.End > line.Start && hangs(l.Runes[line.End-1]) {
			return nil
		}
	}
	// Only change scalar fields. The source layout owns its strings,
	// and realign copies the lines and glyphs it moves.
	c := &cached{layout: *l}
	c.layout.Params.Width = width
	c.layout.Params.KeepSpaces = false
	c.layout.Params.NoWrap = true
	c.layout.Params.Align = Center
	realign(&c.layout, l)
	c.bytes = layoutBytes(c)
	return s.keepLayout(c)
}
