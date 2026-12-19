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
		{"moving-spaced", "左" + strings.Repeat("　", 78) + "右", Scroll, 640, 64, 2},
		{"moving-lines", "上" + strings.Repeat(" ", 40) + "\n下", Scroll, 640, 64, 2},
		{"moving-dense", strings.Repeat("字　", 24), Scroll, 640, 64, 24},
		{"moving-short", strings.Repeat("あ", 10), Scroll, 640, 64, 10},
		{"small-moving-spaced", "左" + strings.Repeat(" ", 40) + "右", Scroll, 640, 63, 0},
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

func TestScrollingArtAllowsForOverlaps(t *testing.T) {
	const at = int64(1500)
	const batch = 64
	const full = 2 * burstRunes * batch
	for _, tc := range []struct {
		name            string
		older, upcoming int
		delay           int64
		want            int
	}{
		{"alone", 0, 0, 0, 4*batch + 128},
		{"overlap", 8, 4, 2000, 4*batch + 12*2*burstRunes + 128},
		{"busy", 8, 24, 2000, full},
		{"after expiry", 0, 64, ScrollLifetime, 4*batch + 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rows []timedComment
			for range tc.older {
				rows = append(rows, timedComment{Body: "先", VposMs: ScrollLeadMS})
			}
			for range batch {
				rows = append(rows, timedComment{Body: "左" + strings.Repeat("　", 78) + "右", VposMs: at + ScrollLeadMS})
			}
			for range tc.upcoming {
				rows = append(rows, timedComment{Body: "後", VposMs: at + tc.delay + ScrollLeadMS})
			}
			cues := makeDanmakuCues(rows)
			var d Overlay
			ms := at - 50
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			rec.Frame(0)
			ms = at
			rec.Frame(25 * time.Millisecond)
			if len(d.Active) != tc.older+batch || d.glyphEstimate != tc.want {
				t.Fatalf("got %d active and hint %d, want %d and %d", len(d.Active), d.glyphEstimate, tc.older+batch, tc.want)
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

func TestScrollingBurstReservesOnceOnAdvance(t *testing.T) {
	for _, tc := range []struct {
		name          string
		older, moving int
		next          string
		want          int
	}{
		{"overlap", 4, 64, "advance", 2 * (4 + 2*64)},
		{"later", 4, 64, "pause", 2 * (4 + 2*64)},
		{"small", 4, 63, "advance", 0},
		{"small relative to older group", 257, 64, "advance", 0},
		{"seek", 4, 64, "seek", 0},
		{"rewind", 4, 64, "rewind", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rows []timedComment
			// This label is still on screen when the burst arrives. It is gone
			// by the time the new scrolling comments reach their recorded time.
			rows = append(rows, timedComment{Body: "古", Commands: []string{"ue"}})
			for range tc.older {
				rows = append(rows, timedComment{Body: "先", VposMs: 1000, Commands: []string{"ue"}})
			}
			for range tc.moving {
				rows = append(rows, timedComment{Body: "a　b", VposMs: 2000 + ScrollLeadMS})
			}
			var d Overlay
			ms := int64(1900)
			cues := makeDanmakuCues(rows)
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			rec.Frame(0)
			ms = 2000
			rec.Frame(100 * time.Millisecond)
			if len(d.Active) != len(rows) {
				t.Fatalf("saw %d labels, want %d", len(d.Active), len(rows))
			}
			if tc.next == "pause" {
				rec.Frame(200 * time.Millisecond)
				if d.glyphEstimate != 0 {
					t.Fatal("reserve while paused")
				}
			}
			ms = 2033
			switch tc.next {
			case "seek":
				d.RebuildActive()
			case "rewind":
				ms = 1983
			}
			rec.Frame(300 * time.Millisecond)
			if d.glyphEstimate != tc.want {
				t.Fatalf("next hint %d, want %d", d.glyphEstimate, tc.want)
			}
			ms += 5
			rec.Frame(400 * time.Millisecond)
			if d.glyphEstimate != 0 {
				t.Fatalf("repeated hint %d", d.glyphEstimate)
			}
		})
	}
}

// The scrolling wave starts a second before the fixed captions recorded
// at the same time. Account for those captions without admitting them early.
func TestScrollingBurstWithPendingCaptions(t *testing.T) {
	const base = 2 * (64 + 64*4)
	for _, tc := range []struct {
		name          string
		fixed, moving int
		body          string
		extra         int
	}{
		{"mixed", 8, 6, "左　右", 8*4 + 6},
		{"fixed only", 8, 0, "左　右", 8 * 4},
		{"mostly scrolling", 1, 8, "左　右", 0},
		{"large second wave", 41, 0, "左　右", 0},
		{"below burst threshold", 63, 0, "字", 63 * 2},
		{"independent burst", 64, 0, "字", 0},
		{"long captions", 1, 0, strings.Repeat("歌", 48), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rows []timedComment
			for range 64 {
				rows = append(rows, timedComment{Body: "先", VposMs: 1800},
					timedComment{Body: "a　bcd", VposMs: 3100})
			}
			for range tc.fixed {
				rows = append(rows, timedComment{Body: tc.body, VposMs: 3100, Commands: []string{"ue"}})
			}
			for range tc.moving {
				rows = append(rows, timedComment{Body: "次", VposMs: 3450})
			}
			// Beyond the lookahead, even a long caption must not affect the hint.
			rows = append(rows, timedComment{Body: strings.Repeat("歌", 48), VposMs: 3134, Commands: []string{"shita"}})
			cues := makeDanmakuCues(rows)
			var d Overlay
			ms := int64(1900)
			rec := ui.NewRecorder(func(c *ui.Context) {
				d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil)
			}, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			rec.Frame(0)
			ms = 2100
			rec.Frame(100 * time.Millisecond)
			ms = 2133
			rec.Frame(117 * time.Millisecond)
			if d.glyphEstimate != base+tc.extra || len(d.Active) != 128 || d.Next != 128 {
				t.Fatalf("hint %d, want %d; active %d, next %d", d.glyphEstimate, base+tc.extra, len(d.Active), d.Next)
			}
			ms = 3100
			rec.Frame(600 * time.Millisecond)
			if want := 128 + tc.moving + tc.fixed; len(d.Active) != want || d.Next != want {
				t.Fatalf("active %d, next %d, want %d", len(d.Active), d.Next, want)
			}
		})
	}
}
