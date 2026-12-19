package danmaku

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// A multi-line comment or spaced-out text can span a large blank area.
// Only shape a label for hit testing when the pointer enters such a box.
// TextLayout indexes its selection ranges in UTF-16 units.
func (item *Label) Hit(box ui.Rect, x, y float32) bool {
	if !box.Contains(x, y) {
		return false
	}
	if item.hitRects == nil {
		if strings.IndexFunc(item.Body, unicode.IsSpace) < 0 {
			return true
		}
		// Rich text keeps trailing spaces, while LabelPainter lets them
		// hang outside the aligned line. Trim only the hanging spaces
		// for hit testing, keeping non-breaking spaces and line breaks.
		lines := strings.Split(item.Body, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimRightFunc(line, func(r rune) bool {
				return unicode.IsSpace(r) && r != '\u00a0' && r != '\u2028'
			})
		}
		body := strings.Join(lines, "\n")
		var shape ui.TextShape
		if item.Style.Position != Scroll {
			shape.Width, shape.Align = box.W, ui.Center
		}
		layout := ui.ShapeRichTextWith([]ui.Span{{Text: body}}, Font(item.FontSize), shape)
		var runs []ui.TextInputRange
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
