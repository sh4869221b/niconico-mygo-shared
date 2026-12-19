package danmaku

import (
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestFixedBurstGlyphHint(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		position   Position
		width      float32
		count      int
		want       int
	}{
		{"fitted", strings.Repeat("あ", 96), Top, 640, 64, 96},
		{"clipped", strings.Repeat("あ", 96), Bottom, 1280, 64, 52},
		{"multiline", strings.Repeat("い", 30) + "\n" + strings.Repeat("う", 26), Bottom, 480, 64, 56},
		{"spaced", "左" + strings.Repeat("　", 96) + "右", Top, 640, 64, 2},
		{"moving", strings.Repeat("あ", 96), Scroll, 640, 64, 24},
		{"short", "字幕", Top, 640, 64, 2},
		{"small-fitted", strings.Repeat("あ", 96), Top, 640, 8, 96},
		{"small-clipped", strings.Repeat("あ", 96), Bottom, 1280, 8, 52},
		{"small-spaced", "左" + strings.Repeat("　", 96) + "右", Top, 640, 32, 0},
		{"small-moving", strings.Repeat("あ", 96), Scroll, 640, 32, 0},
		{"single", strings.Repeat("あ", 240), Top, 640, 1, 0},
		{"below-threshold", strings.Repeat("あ", 31), Top, 640, 8, 0},
		{"at-threshold", strings.Repeat("あ", 32), Top, 640, 8, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := tc.count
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
			maxHint := want
			if want != 0 {
				maxHint += 128
			}
			if len(d.Active) != count || d.glyphEstimate < want || d.glyphEstimate > maxHint {
				t.Fatalf("active %d, glyph hint %d, want %d plus at most one scratch buffer", len(d.Active), d.glyphEstimate, want)
			}
			rec.Frame(time.Second)
			if d.glyphEstimate != 0 {
				t.Fatal("paused frame reserved another burst")
			}
		})
	}
}

func TestOppositeCaptionAdjustmentsKeepScratch(t *testing.T) {
	// Each pair still needs 48 visible runes in total. Keep the
	// usual margin for clipping even when the adjustments cancel.
	rows := make([]timedComment, 64)
	bodies := []string{strings.Repeat("い", 46), "左" + strings.Repeat("　", 62) + "右"}
	for i := range rows {
		rows[i] = timedComment{Body: bodies[i%2], Commands: []string{"ue"}}
	}
	cues := makeDanmakuCues(rows)
	start := &StartMetrics{Entries: make(map[MeasureKey]Metrics)}
	for _, cue := range cues[:2] {
		start.Entries[cue.MeasureKey()] = Metrics{Width: 640, Height: 20, FontSize: 16, FitWidth: 640}
	}
	var d Overlay
	rec := ui.NewRecorder(func(c *ui.Context) {
		d.Draw(c, ui.Rect{W: 640, H: 360}, cues, 0, start)
	}, ui.RecorderOptions{Width: 640, Height: 360})
	defer rec.Close()
	rec.Frame(0)
	if want := 2 * (32*48 + 64); d.glyphEstimate != want {
		t.Fatalf("got glyph hint %d, want %d", d.glyphEstimate, want)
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
