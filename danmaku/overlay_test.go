package danmaku

import (
	"strings"
	"testing"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestFixedHitIgnoresTrailingSpaces(t *testing.T) {
	label := Label{Body: "ABC          \nABC　　　", FontSize: 26, Style: Style{Position: Top}}
	w, h := ui.MeasureTextExtent(label.Body, Font(label.FontSize), 0, false)
	box := ui.Rect{W: w + LabelWidthAllowance, H: h}
	for _, y := range []float32{h / 4, 3 * h / 4} {
		if !label.Hit(box, box.W/2, y) || label.Hit(box, 1, y) {
			t.Fatalf("fixed label hit region does not match the centered line at y=%v", y)
		}
	}
}

func TestStartMetricsRefitAfterWidthChange(t *testing.T) {
	cue := Cue{Body: strings.Repeat("W", 20), Start: 100, End: 100 + FixedLifetime, Style: Style{Position: Top, Size: 26}}
	key := cue.MeasureKey()
	wide := Measure(key, 960, 360, 0, ui.MeasureTextExtent)
	want := Measure(key, 240, 360, 0, ui.MeasureTextExtent)
	for _, stage := range []string{"lookahead", "reservation", "draw"} {
		t.Run(stage, func(t *testing.T) {
			d := Overlay{Width: 240, Height: 360}
			batch := &StartMetrics{Entries: map[MeasureKey]Metrics{key: wide}, ThroughMS: 200}
			var got Metrics
			switch stage {
			case "lookahead":
				d.PrepareUpcoming([]Cue{cue}, 0, func() bool { return true }, batch)
				got = d.Prewarm.Prepared[key]
			case "reservation":
				got = d.reservationMeasure(cue, batch)
			case "draw":
				got, _ = d.measureWithStart(cue, batch)
			}
			if got != want || len(batch.Entries) != 0 {
				t.Fatalf("got %+v, want %+v, remaining entries %d", got, want, len(batch.Entries))
			}
		})
	}
}
