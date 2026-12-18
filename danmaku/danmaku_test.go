package danmaku

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func TestStyleFirstMatch(t *testing.T) {
	for _, tc := range []struct {
		commands []string
		want     Style
	}{
		{nil, Style{Scroll, 26, 0xffffff}},
		{[]string{" NAKA ", "shita", "medium", "big", "black", "red"}, Style{Scroll, 26, 0}},
		{[]string{"Ue", "small", "MarineBlue", "blue"}, Style{Top, 15, 0x3399ff}},
		{[]string{"shita", "big", "#FFxxAA", "#Af34b5"}, Style{Bottom, 38, 0xaf34b5}},
	} {
		if got := ParseStyle(tc.commands); got != tc.want {
			t.Errorf("%v: %+v", tc.commands, got)
		}
	}
}

func TestCueEntranceOrder(t *testing.T) {
	type row struct {
		body     string
		ms       int64
		commands []string
	}
	for _, reverse := range []bool{false, true} {
		rows := []row{
			{"fixed", 0, []string{"ue"}},
			{"early", 0, nil},
			{strings.Repeat(" ", 240) + "hidden", 200, nil},
			{"moving", 1000, nil},
			{"bottom", 1000, []string{"shita"}},
			{"late", 1100, nil},
		}
		if reverse {
			slices.Reverse(rows)
		}
		got := Cues(rows, func(r *row) (string, int64, []string) { return r.body, r.ms, r.commands })
		var want []Cue
		for i, r := range rows {
			if strings.HasSuffix(r.body, "hidden") {
				continue
			}
			style := ParseStyle(r.commands)
			start := r.ms
			if style.Position == Scroll {
				start -= 1000
			}
			want = append(want, Cue{r.body, start, r.ms + 3000, style, uint16(i)})
		}
		slices.SortStableFunc(want, func(a, b Cue) int { return cmp.Compare(a.Start, b.Start) })
		if !slices.Equal(got, want) {
			t.Fatalf("got %+v want %+v", got, want)
		}
		for _, c := range got {
			if c.CommentTime() != time.Duration(rows[c.Row].ms)*time.Millisecond {
				t.Error("lost original timestamp", c)
			}
		}
	}
}

func TestMeasureFixedAndScrolling(t *testing.T) {
	if EffectiveFontSize(11) != 26 || EffectiveFontSize(73) != 26 || !ValidFontSize(12) || !ValidFontSize(72) {
		t.Fatal("font size limits")
	}
	for _, fixed := range []bool{false, true} {
		calls := 0
		extent := func(body string, font ui.Font, width float32, centered bool) (float32, float32) {
			calls++
			if body != "one\ntwo" || font.Family != "Arial" || font.Lang != "ja" || font.LineHeight != 1.15 || font.Weight != 700 {
				t.Fatal("unexpected font", font)
			}
			if centered != (calls == 3) || centered && width != 130.5 {
				t.Errorf("call %d width %v centered %v", calls, width, centered)
			}
			return 10 * font.Size, 2 * font.Size
		}
		m := Measure(MeasureKey{"one\ntwo", 26, fixed}, 134, 360, 0, extent)
		if fixed && (calls != 3 || m != (Metrics{130, 26, 13, 134})) {
			t.Errorf("fixed %+v calls %d", m, calls)
		}
		if !fixed && (calls != 1 || m != (Metrics{260, 52, 26, 134})) {
			t.Errorf("moving %+v calls %d", m, calls)
		}
	}
	if got := Bounds(ui.Rect{W: 800}, ui.Rect{X: 220, W: 360, H: 360}); got.W != 640 || got.X != 80 {
		t.Fatal(got)
	}
}
