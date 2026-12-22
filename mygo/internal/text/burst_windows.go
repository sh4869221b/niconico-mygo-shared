//go:build amd64 || arm64

package text

import "strings"

// PrimeLabels fills the ordinary layout cache with natural-width labels.
// DirectWrite resolves each paragraph separately within one text layout.
// Restrict this to short Japanese and Latin labels. A miss is harmless:
// the caller always uses Layout for the actual measurement.
func (s *System) PrimeLabels(labels []string, style Style) {
	if len(labels) < 8 || len(labels) > 32 || style.Lang != "ja" || style.LetterSpacing != 0 || style.Features != "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	e, ok := s.engine().(*dwrite)
	if !ok {
		return
	}
	var parts [32]string
	n := 0
	p := Params{Style: style, KeepSpaces: true}
	for _, body := range labels {
		p.Text = body
		if s.layouts[p] != nil || !simpleLabel(body) || mayBeNumber([]rune(body), style, nil, false) {
			continue
		}
		duplicate := false
		for _, v := range parts[:n] {
			if v == body {
				duplicate = true
				break
			}
		}
		if !duplicate {
			parts[n] = body
			n++
		}
	}
	if n < 8 {
		return
	}
	// Match LayoutFrom's ownership of style strings.
	style.Family = strings.Clone(style.Family)
	style.Lang = strings.Clone(style.Lang)
	p.Style = style
	e.resetScratch()
	m := metricsOf(s.font(style), style)
	chars := []rune(strings.Join(parts[:n], "\n"))
	lines := e.shapeText(chars, style, nil, 0, false, false)
	if len(lines) != n {
		return
	}
	offset := 0
	for i, body := range parts[:n] {
		sl := lines[i]
		end := sl.end
		if i+1 < n {
			end--
		}
		if sl.start != offset || end <= offset || end > len(chars) || string(chars[offset:end]) != body {
			return
		}
		offset = sl.end
		// DirectWrite may include a separate zero-width newline run or
		// append its cluster to the last text run. Keep only the label.
		for len(sl.runs) > 0 && sl.runs[len(sl.runs)-1].start == end {
			sl.runs = sl.runs[:len(sl.runs)-1]
		}
		if len(sl.runs) > 0 {
			last := &sl.runs[len(sl.runs)-1]
			if last.end == end+1 && end < sl.end {
				last.end = end
				for len(last.glyphs) > 0 && last.glyphs[len(last.glyphs)-1].Cluster == end {
					last.glyphs = last.glyphs[:len(last.glyphs)-1]
				}
			}
		}
		if !singleParagraph(sl, end) {
			continue
		}
		sl.end = end
		p.Text = strings.Clone(body)
		c := &cached{layout: Layout{Params: p, Runes: []rune(body)}}
		l := &c.layout
		c.line[0] = line(p, chars, sl, -sl.start, false, m, &l.Height, make([]Glyph, 0, glyphCount(sl)), &s.starts, nil)
		l.Lines = c.line[:]
		l.Width = c.line[0].Width
		c.bytes = layoutBytes(c)
		s.made++
		s.keepLayout(c)
	}
}

func simpleLabel(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 32 && r <= 126 || r >= 0x3041 && r <= 0x3096 || r >= 0x30a1 && r <= 0x30fa || r >= 0x4e00 && r <= 0x9fff) {
			return false
		}
	}
	return true
}

func singleParagraph(sl shapedLine, end int) bool {
	pos := sl.start
	for _, r := range sl.runs {
		if r.start != pos || r.end > end || len(r.glyphs) == 0 {
			return false
		}
		for _, g := range r.glyphs {
			if g.Cluster < r.start || g.Cluster >= r.end || g.RTL {
				return false
			}
		}
		pos = r.end
	}
	return pos == end
}
