package danmaku

import (
	"unicode"
	"unicode/utf8"
)

// glyphBudget estimates painter capacity for a single entrance batch.
// It cannot change placement, admission or the lifetime of a label.
type glyphBudget struct {
	base, older               int
	multiple                  bool
	moving, spare, adjustment int
	adjusted                  bool
}

func (b *glyphBudget) admit(position Position, body string, width, viewport float32) {
	if position == Scroll {
		b.moving++
		if b.base > 0 && len(body) > burstRunes {
			// Discount a full two-pass estimate only if less than half
			// is needed for non-space runes.
			if slots := burstGlyphHint(body); slots < burstRunes && utf8.RuneCountInString(body) >= burstRunes {
				b.spare += 2*burstRunes - slots
			}
		}
	} else if b.multiple && len(body) > burstRunes {
		delta := fixedGlyphAdjustment(body, width, viewport, b.base > 0)
		// Opposite adjustments can cancel. The painter still needs scratch.
		b.adjusted = b.adjusted || delta != 0
		b.adjustment += delta
	}
}

func (b glyphBudget) estimate(pending []Cue, ms int64) int {
	// Leave room for overlapping waves of scrolling art. Look ahead at
	// most one cue per sparse row, and shrink only above half the base.
	spare := b.spare - 2*burstRunes*b.older
	for i := 0; spare > b.base/2 && i < len(pending) && pending[i].Start-ms < ScrollLifetime; i++ {
		spare -= 2 * burstRunes
	}
	if spare > b.base/2 {
		b.adjustment -= spare
		b.adjusted = true
	}
	if b.adjustment >= fixedGlyphMinimum || b.base > 0 && b.adjusted {
		// Keep a two-pass scratch allowance even for clipped labels.
		return min(burstGlyphLimit, b.base+b.adjustment+2*64)
	}
	return b.base
}

func (b glyphBudget) needsScrollingHint() bool {
	// For a large entrance over an existing group, scan at most four
	// older labels per new one on the first moving frame.
	return b.moving >= burstBatch && b.older > 0 && b.older <= 4*b.moving
}

func burstSize(pending []Cue, ms int64) (count, glyphs int) {
	if len(pending) < burstBatch || pending[burstBatch-1].Start > ms {
		return 0, 0
	}
	for i := range pending {
		c := &pending[i]
		if c.Start > ms {
			break
		}
		if c.End > ms {
			count++
			glyphs += 2 * min(burstRunes, utf8.RuneCountInString(c.Body))
		}
	}
	return count, glyphs
}

// Bound the expanded hint by the previous maximum for 15,000 rows.
const (
	burstRunes      = 24
	burstBatch      = 64
	burstGlyphLimit = 2 * burstRunes * 15000
	// Below 64 rows, reserve only for a group of long captions larger
	// than a single 240-rune label, including both outline and fill.
	fixedGlyphMinimum = 2 * 256
)

// Return the change to the base hint for a fixed caption. Shrinking
// long captions to fit can reveal more than 24 glyphs. Spacing in
// comment art can leave far fewer visible. Never shrink the estimate
// just because the caption is clipped: other lines might still fit.
func fixedGlyphAdjustment(body string, width, viewport float32, reserved bool) int {
	n, total := 0, 0
	for _, r := range body {
		total++
		if !unicode.IsSpace(r) {
			n++
		}
	}
	if reserved && total >= burstRunes && n <= burstRunes {
		// ReserveBurst counted a full 24 runes, including whitespace.
		return 2 * (n - burstRunes)
	}
	if width > viewport {
		n = min(n, int(float32(n)*viewport/width)+4)
	}
	if n <= burstRunes {
		return 0
	}
	if reserved {
		n -= burstRunes
	}
	return 2 * n
}

// Scrolling labels start outside the clip. On the first moving frame
// after a burst, estimate both passes of the labels still active one
// entrance lead later. Ignore spaces and rows that are about to expire.
func scrollingGlyphs(active []Label, ms int64, pending []Cue) int {
	until := ms + ScrollLeadMS
	glyphs := 0
	for i := range active {
		item := &active[i]
		if item.End > until {
			glyphs += burstGlyphHint(item.Body)
		}
	}
	glyphs = min(glyphs, burstGlyphLimit)
	// Fixed captions recorded alongside the wave enter one lead later.
	// Limit the lookahead to one cue per active label and a quarter of
	// the current estimate. Larger waves get their own entrance hint.
	if n := len(active); len(pending) > n && pending[n].Start <= until {
		return glyphs
	}
	fixed, moving, captions := 0, 0, 0
	for i := range pending {
		c := &pending[i]
		if c.Start > until {
			break
		}
		slots := burstGlyphHint(c.Body)
		if c.Style.Position == Scroll {
			// These rows are still entering the clip. Allow one of two passes.
			moving += slots / 2
		} else {
			captions++
			// Leave another burst or a caption needing its fitted width
			// to the existing entrance estimate.
			if captions >= burstBatch || slots == 2*burstRunes {
				return glyphs
			}
			fixed += slots
		}
		if fixed+moving > glyphs/4 {
			return glyphs
		}
	}
	// Avoid growing for a continuous stream of mostly clipped text.
	if fixed < moving {
		return glyphs
	}
	return min(burstGlyphLimit, glyphs+fixed+moving)
}

// Count both passes of visible text up to the per-row burst estimate.
func burstGlyphHint(body string) int {
	n := 0
	for _, r := range body {
		if !unicode.IsSpace(r) {
			n++
			if n == burstRunes {
				break
			}
		}
	}
	return 2 * n
}
