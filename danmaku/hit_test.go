package danmaku

import (
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// Follow the same pointer path as poster selection. Sample glyphs from
// the painter so the test does not assume any particular font metrics.
func TestHitMatchesPaintedAlignment(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		position   Position
	}{
		{"right-to-left", "שלום　　　　　　", Scroll},
		{"mixed lines", "ABC　　　　　　\nשלום", Scroll},
		{"line separator", "ABC　　　　　　\u2028ABC", Top},
		{"paragraph separator", "ABC　　　　　　\u2029ABC", Top},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var commands []string
			if tc.position == Top {
				commands = []string{"ue"}
			}
			cues := makeDanmakuCues([]timedComment{{Body: tc.body, VposMs: 1000, Commands: commands}})
			var d Overlay
			r := ui.Rect{W: 640, H: 360}
			ms := int64(2000)
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cues, ms, nil) }, ui.RecorderOptions{Width: 640, Height: 360})
			defer rec.Close()
			for i := range 2 {
				frame := rec.Frame(time.Duration(i) * time.Second)
				if len(d.Active) != 1 {
					t.Fatal("missing active label")
				}
				label := &d.Active[0]
				box := label.Bounds(r, ms)
				visible := 0
				for _, g := range frame.Glyphs {
					if g.Color.R == 0 { // black outline
						continue
					}
					x, y := g.X+g.W/2, g.Y+g.H/2
					if !box.Contains(x, y) {
						continue
					}
					visible++
					if !label.Hit(box, x, y) {
						t.Errorf("missed painted glyph at (%g, %g) in %v", x, y, box)
					}
				}
				if visible == 0 {
					t.Fatal("no visible fill glyphs")
				}
				if tc.name == "right-to-left" && label.Hit(box, box.X+box.W/10, box.Y+box.H/2) {
					t.Fatal("blank left margin intercepted the pointer")
				}
				ms += 100
			}
		})
	}
}

func TestHitTextLineEnds(t *testing.T) {
	const body = "上　\u2028下   \n　\n  後\u00a0　"
	if got := hitText(body); got != "上\u2028下\n\n  後\u00a0" {
		t.Fatalf("altered lines or spacing: %q", got)
	}
}

func TestHitCachesWholeBoxAndRejectsBlank(t *testing.T) {
	box := ui.Rect{W: 120, H: 30}
	l := Label{Body: "コメント", FontSize: 20}
	if l.Hit(box, -1, 1) || l.hitRects != nil {
		t.Fatal("tested text outside the clip")
	}
	if !l.Hit(box, 1, 1) || l.hitRects == nil {
		t.Fatal("did not cache gap-free box")
	}
	box.X = 200
	if l.Hit(box, 1, 1) || !l.Hit(box, 201, 1) {
		t.Fatal("cached hit did not follow the moving box")
	}
	blank := Label{Body: "　  ", FontSize: 20}
	if blank.Hit(box, 201, 1) || blank.Hit(box, 201, 1) {
		t.Fatal("blank label intercepted pointer")
	}
}

func BenchmarkLabelHit(b *testing.B) {
	for _, tc := range []struct{ name, body string }{
		{"Japanese", strings.Repeat("日本語", 80)},
		{"Spaced", "歌詞  テスト 🎵\n Hello　　World"},
	} {
		label := Label{Body: tc.body, FontSize: 25, Style: Style{Position: Top}}
		w, h := ui.MeasureTextExtent(tc.body, Font(25), 0, false)
		box := ui.Rect{W: w + LabelWidthAllowance, H: h}
		for _, path := range []string{"First", "Warm"} {
			b.Run(tc.name+"/"+path, func(b *testing.B) {
				item := label
				item.Hit(box, w/2, h/4)
				b.ReportAllocs()
				for b.Loop() {
					if path == "First" {
						item = label
					}
					item.Hit(box, w/2, h/4)
				}
			})
		}
	}
}
