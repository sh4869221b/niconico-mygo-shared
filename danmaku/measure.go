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
