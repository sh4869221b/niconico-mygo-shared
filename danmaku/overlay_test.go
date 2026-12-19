package danmaku

import (
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestFixedBurstGlyphHint(t *testing.T) {
	const count = 64
	for _, tc := range []struct {
		name, body string
		position   Position
		width      float32
		want       int
	}{
		{"fitted", strings.Repeat("あ", 96), Top, 640, 96},
		{"clipped", strings.Repeat("あ", 96), Bottom, 1280, 52},
		{"multiline", strings.Repeat("い", 30) + "\n" + strings.Repeat("う", 26), Bottom, 480, 56},
		{"spaced", "左" + strings.Repeat("　", 96) + "右", Top, 640, 24},
		{"moving", strings.Repeat("あ", 96), Scroll, 640, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cues := make([]Cue, count)
			for i := range cues {
				cues[i] = Cue{Row: uint16(i), Body: tc.body, End: FixedLifetime, Style: Style{Position: tc.position, Size: 26}}
				if tc.position == Scroll {
					cues[i].End = ScrollLifetime
				}
			}
			// Supply geometry independently of the host's font fallback.
			start := &StartMetrics{Entries: map[MeasureKey]Metrics{cues[0].MeasureKey(): {
				Width: tc.width, Height: 20, FontSize: 16, FitWidth: 640,
			}}}
			var d Overlay
			rec := ui.NewRecorder(func(c *ui.Context) {
				d.Draw(c, ui.Rect{W: 640, H: 360}, cues, 1000, start)
			}, ui.RecorderOptions{Width: 640, Height: 360})
			defer rec.Close()
			rec.Frame(0)
			want := 2 * count * tc.want
			if len(d.Active) != count || d.glyphEstimate < want || d.glyphEstimate > want+128 {
				t.Fatalf("active %d, glyph hint %d, want %d plus at most one scratch buffer", len(d.Active), d.glyphEstimate, want)
			}
			rec.Frame(time.Second)
			if d.glyphEstimate != 0 {
				t.Fatal("paused frame reserved another burst")
			}
		})
	}
}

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
