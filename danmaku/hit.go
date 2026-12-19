package danmaku

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// A gap-free label covers the whole box. Keep this marker distinct
// from the empty set of hit regions returned for a blank line.
var wholeLabelHit = &[]ui.Rect{}

// Hit tests a point in the displayed frame, on the overlay's UI thread.
// A multiline comment or spaced-out text can span a large blank area.
// Only shape a label for hit testing when the pointer enters such a box.
// TextLayout indexes its selection ranges in UTF-16 units.
func (item *Label) Hit(box ui.Rect, x, y float32) bool {
	if !box.Contains(x, y) {
		return false
	}
	if item.hitRects == wholeLabelHit {
		return true
	}
	if item.hitRects == nil {
		if strings.IndexFunc(item.Body, unicode.IsSpace) < 0 {
			item.hitRects = wholeLabelHit
			return true
		}
		body := hitText(item.Body)
		// A right-to-left paragraph in a scrolling label is aligned
		// to the right edge of the original, untrimmed box.
		shape := ui.TextShape{Width: max(box.W, 1)}
		if item.Style.Position != Scroll {
			shape.Align = ui.Center
		}
		layout := ui.ShapeRichTextWith([]ui.Span{{Text: body}}, Font(item.FontSize), shape)
		var buf [8]ui.TextInputRange
		runs := buf[:0]
		start, end := 0, 0
		for _, ch := range body {
			if unicode.IsSpace(ch) {
				if start < end {
					runs = append(runs, ui.TextInputRange{Start: start, End: end})
				}
				start = end + utf16.RuneLen(ch)
			}
			end += utf16.RuneLen(ch)
		}
		if start < end {
			runs = append(runs, ui.TextInputRange{Start: start, End: end})
		}
		rects := layout.SelectionRects(runs...)
		item.hitRects = &rects
	}
	for _, r := range *item.hitRects {
		if r.Contains(x-box.X, y-box.Y) {
			return true
		}
	}
	return false
}

// Keep the explicit breaks and non-breaking spaces, but remove hanging
// spaces before each break just as the label painter does.
func hitText(body string) string {
	lineBreak := func(r rune) bool { return r == '\n' || r == '\u2028' || r == '\u2029' }
	hanging := func(r rune) bool { return !lineBreak(r) && r != '\u00a0' && unicode.IsSpace(r) }
	var out strings.Builder
	start := 0
	for i, r := range body {
		if !lineBreak(r) {
			continue
		}
		line := strings.TrimRightFunc(body[start:i], hanging)
		if len(line) < i-start {
			out.WriteString(line)
			start = i // the next span includes the break itself
		}
	}
	tail := strings.TrimRightFunc(body[start:], hanging)
	if start == 0 {
		return tail
	}
	out.WriteString(tail)
	return out.String()
}
