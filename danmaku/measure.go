package danmaku

import (
	"strings"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// LabelWidthAllowance is shared between text layout and the painted rectangle.
const LabelWidthAllowance = 0.5

// MeasureKey identifies the metrics shared by labels in one viewport.
type MeasureKey struct {
	Body  string
	Size  float32
	Fixed bool
}

// Metrics describes the measured text. Fixed labels must be remeasured
// when the available width no longer matches FitWidth.
type Metrics struct {
	Width, Height, FontSize float32
	FitWidth                float32
}

// Font returns the overlay typeface for a given logical pixel size.
func Font(size float32) ui.Font {
	return ui.Font{Family: "Arial", Size: size, Weight: 700, Lang: "ja", LineHeight: 1.15}
}

// Bounds expands narrow pictures up to a 16:9 overlay within the viewport.
func Bounds(view, picture ui.Rect) ui.Rect {
	w := min(view.W, max(picture.W, picture.H*16/9))
	picture.X += (picture.W - w) / 2
	picture.W = w
	return picture
}

// Measure calculates label geometry, shrinking fixed text to fit before
// centering multi-line labels. The caller supplies its layout extent function.
func Measure(key MeasureKey, viewWidth, viewHeight float32, fontSize int, extent func(string, ui.Font, float32, bool) (float32, float32)) Metrics {
	sizeAt360 := key.Size * float32(EffectiveFontSize(fontSize)) / DefaultFontSize
	size := max(6, sizeAt360*viewHeight/360)
	font := Font(size)
	width, height := extent(key.Body, font, 0, false)
	if key.Fixed {
		// Fixed comments should remain readable even when a line is wider than the picture.
		if width > viewWidth-4 || height > viewHeight-4 {
			font.Size *= max(0.15, min((viewWidth-4)/width, (viewHeight-4)/height))
			width, height = extent(key.Body, font, 0, false)
		}
		if strings.Contains(key.Body, "\n") {
			width, height = extent(key.Body, font, width+LabelWidthAllowance, true)
		}
	}

	return Metrics{width, height, font.Size, viewWidth}
}

// The same text, size and alignment share metrics within a video viewport.
// Cache only numeric geometry for the whole video. Shaped layouts
// live only with the active labels in Overlay.
func (c Cue) MeasureKey() MeasureKey {
	return MeasureKey{Body: c.Body, Size: c.Style.Size, Fixed: c.Style.Position != Scroll}
}

// Moving text depends only on the height. Fixed text can shrink or align
// multiple lines to the available width. Keep at most one value per key.
func (d *Overlay) CachedMeasure(key MeasureKey) (Metrics, bool) {
	m, ok := d.Measures[key]
	return m, ok && (!key.Fixed || m.FitWidth == d.Width)
}

func (d *Overlay) MeasureCue(c Cue) Metrics {
	m, _ := d.measureWithStart(c, nil)
	return m
}

func (d *Overlay) measureWithStart(c Cue, start *StartMetrics) (Metrics, ui.LabelLayout) {
	var layout ui.LabelLayout
	key := c.MeasureKey()
	if m, ok := d.CachedMeasure(key); ok {
		if _, ok := d.startMeasure(start, c, key); ok {
			delete(start.Entries, key)
		}
		return m, layout
	}
	m, prepared := d.startMeasure(start, c, key)
	if prepared {
		delete(start.Entries, key)
		delete(d.Prewarm.Prepared, key)
	} else if m, prepared = d.Prewarm.Prepared[key]; prepared {
		delete(d.Prewarm.Prepared, key)
	} else {
		layout = d.labels.NewLayout()
		m = Measure(key, d.Width, d.Height, d.FontSize, layout.Extent)
	}
	// The player owns one cue list (at most 15,000 comments).
	if d.Measures == nil {
		d.Measures = make(map[MeasureKey]Metrics)
	}
	d.Measures[key] = m
	return m, layout
}

func (d *Overlay) measureUncached(key MeasureKey) Metrics {
	return Measure(key, d.Width, d.Height, d.FontSize, d.labels.Extent)
}
