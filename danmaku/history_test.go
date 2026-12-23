package danmaku

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

func checkLiveCues(t *testing.T, cues []Cue, ms int64, got []Label) {
	t.Helper()
	n := 0
	for _, c := range cues {
		if c.Start > ms || c.End <= ms {
			continue
		}
		if n >= len(got) || got[n].Row != c.Row || got[n].Start != c.Start || got[n].End != c.End ||
			got[n].Style != c.Style || got[n].Body != c.Body {
			t.Fatalf("at %d, missing or changed cue %d in slot %d", ms, c.Row, n)
		}
		n++
	}
	if n != len(got) {
		t.Fatalf("at %d, got %d live labels, want %d", ms, len(got), n)
	}
}

// Seeking to the end used to shape all 15,000 distinct bodies because
// no two successive entrances are a full lifetime apart.
func TestDanmakuBoundedColdSeek(t *testing.T) {
	rows := make([]timedComment, 15000)
	for i := range rows {
		rows[i] = timedComment{VposMs: 1000 + int64(i)*240, Body: fmt.Sprintf("弾幕 %05d", i)}
	}
	cues := makeDanmakuCues(rows)
	target := cues[len(cues)-1].Start + 120
	var d Overlay
	r := ui.Rect{W: 640, H: 360}
	ms := target
	view := ui.NewTester(func(c *ui.Context) { d.Draw(c, r, cues, ms, nil) }, 640, 360)
	view.Frame()
	want := slices.Clone(d.Active)
	checkLiveCues(t, cues, target, want)
	if len(want) != 17 || len(d.Measures) >= len(want)+placementHistory {
		t.Fatalf("cold seek: %d active, %d measured", len(want), len(d.Measures))
	}
	cut := d.placement.cut
	pixels := sha256.Sum256(view.Image().Pix)
	t.Logf("cold seek to %d ms: %d/%d measured, %d live, last cut %d ms", ms, len(d.Measures), len(cues), len(want), cut)
	check := func() {
		t.Helper()
		ms = target
		view.Frame()
		if !slices.Equal(d.Active, want) || sha256.Sum256(view.Image().Pix) != pixels {
			t.Fatal("playback and cold seek differ")
		}
	}
	// Play through the last boundary without issuing a seek at the cut.
	d = Overlay{}
	for ms = cut - 1500; ms < target; ms += 100 {
		view.Frame()
		checkLiveCues(t, cues, ms, d.Active)
	}
	check()
	ms = cut - 1
	view.Frame()
	check()
	r.W, r.H = 427, 250
	view.Frame()
	checkLiveCues(t, cues, ms, d.Active)
	r.W, r.H = 640, 360
	check()
}

func TestDanmakuExpiredFixedInsideLiveRun(t *testing.T) {
	rows := make([]timedComment, 15000)
	for i := range rows[:len(rows)-3] {
		rows[i] = timedComment{VposMs: 250, Body: fmt.Sprintf("固定 %05d", i), Commands: []string{"ue"}}
	}
	copy(rows[len(rows)-3:], []timedComment{
		{VposMs: 1000, Body: "先行"},
		{VposMs: 1550, Body: "後続"},
		{VposMs: 3250, Body: "上", Commands: []string{"ue"}},
	})
	cues := makeDanmakuCues(rows)
	var d Overlay
	view := ui.NewTester(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 640, H: 360}, cues, 3250, nil) }, 640, 360)
	view.Frame()
	checkLiveCues(t, cues, 3250, d.Active)
	if len(d.Active) != 3 || len(d.Measures) != 3 || len(d.placement.fixedOrder) != 1 {
		t.Fatalf("measured %d, live %d, fixed order %d", len(d.Measures), len(d.Active), len(d.placement.fixedOrder))
	}
	t.Logf("%d fixed labels just expired between live entrances, measured only %d live labels", len(rows)-3, len(d.Measures))
}

func TestDanmakuHistoryPlaybackAndSeek(t *testing.T) {
	cues := benchmarkCues(true, true)
	var playing, cold Overlay
	var ms int64
	r := ui.Rect{W: 427, H: 250}
	view := ui.NewTester(func(c *ui.Context) { playing.Draw(c, r, cues, ms, nil) }, 427, 250)
	other := ui.NewTester(func(c *ui.Context) { cold.Draw(c, r, cues, ms, nil) }, 427, 250)
	view.Frame()
	if len(playing.placement.cuts) < 2 {
		t.Fatal("mixed fixture did not cross multiple history boundaries")
	}
	for _, at := range playing.placement.cuts {
		for ; ms < at-1; ms = min(ms+500, at-1) {
			view.Frame()
		}
		for _, ms = range []int64{at - 1, at, at + 1} {
			view.Frame()
			checkLiveCues(t, cues, ms, playing.Active)
			cold = Overlay{}
			other.Frame()
			if !slices.Equal(playing.Active, cold.Active) {
				t.Fatalf("placements or order differ at %d ms", ms)
			}
			live := len(cold.Active)
			if len(cold.Measures) >= live+max(placementHistory, live)+MeasuresPerFrame {
				t.Fatalf("at %d ms with %d live, measured %d", ms, live, len(cold.Measures))
			}
		}
	}
	t.Logf("mixed playback and cold seeks match around %d cuts: %v", len(playing.placement.cuts), playing.placement.cuts)
}

func TestPlacementCutsByExpiry(t *testing.T) {
	var rows []timedComment
	add := func(ms int64, commands ...string) {
		for range placementHistory {
			rows = append(rows, timedComment{Body: "字幕", VposMs: ms, Commands: commands})
		}
	}
	// The first fixed group enters after the moving group but expires
	// before it. The group at 4000 starts exactly at a cut. A long gap
	// then resets the history without an extra cut at 7000.
	add(500, "ue")
	add(1000)
	add(4000, "shita")
	// Both groups expire together. Counting each independently could
	// produce two cuts at 20000 instead of one.
	add(17000)
	add(17000, "ue")
	rows = append(rows, timedComment{Body: "最後", VposMs: 20500, Commands: []string{"shita"}})
	if got, want := placementCuts(makeDanmakuCues(rows)), []int64{3500, 4000, 20000}; !slices.Equal(got, want) {
		t.Fatalf("cuts %v, want %v", got, want)
	}
}

func TestFixedPriorityWindowAcrossSeeks(t *testing.T) {
	cues := benchmarkCues(false, false)
	var moving []int
	for i, cue := range cues {
		if cue.Style.Position == Scroll {
			moving = append(moving, i)
		}
	}
	p := placement{cut: 3500}
	for _, n := range []int{0, 10, 24, 170, 510, 45, 312, 37, len(moving) - 1, 0} {
		i := moving[n]
		var want []int
		for j := i + 1; j < len(cues) && cues[j].Start < cues[i].End; j++ {
			if cues[j].Style.Position != Scroll && cues[j].End > p.cut {
				want = append(want, j)
			}
		}
		got := p.fixedPath(cues, i)
		if !slices.Equal(got, want[:min(MeasuresPerFrame, len(want))]) ||
			!slices.Equal(p.fixedOrder, want[:min(MeasuresPerFrame+1, len(want))]) {
			t.Fatalf("moving row %d: reserved %v, indexed %v, all crossings %v", i, got, p.fixedOrder, want)
		}
	}
}

// A whole burst can be inside a moving cue's path before any of its
// fixed labels are due, even beyond the speculative time horizon.
func TestDanmakuFixedReservationBudget(t *testing.T) {
	for _, tc := range []struct {
		moving   int
		at       int64
		distinct bool
	}{
		{1, 3999, true}, {64, 2000, true}, {2, 3000, false},
	} {
		rows := make([]timedComment, 15000)
		for i := range rows {
			if i < tc.moving {
				rows[i] = timedComment{Body: "流れる", VposMs: 1000}
				continue
			}
			body := "固定"
			if tc.distinct {
				body += strconv.Itoa(i)
			}
			rows[i] = timedComment{Body: body, VposMs: tc.at, Commands: []string{"ue"}}
		}
		cues := makeDanmakuCues(rows)
		var d Overlay
		r := ui.Rect{W: 640, H: 360}
		var frame time.Time
		view := ui.NewTesterWith(func(c *ui.Context) {
			frame = c.Now()
			d.Draw(c, r, cues, 0, nil)
		}, 640, 360, ui.TesterOptions{Now: time.Unix(1, 0)})
		view.Frame()
		if len(d.Active) != tc.moving || d.Next != tc.moving || d.Prewarm.Frame != frame {
			t.Fatalf("changed entrances or did not charge the frame for %+v", tc)
		}
		d.PrepareFrame(r, d.Prewarm.Scale, cues, 0, frame, d.Prewarm.Revision, nil)
		want := 2
		if tc.distinct {
			want = 1 + MeasuresPerFrame
		}
		if len(d.Measures) != want || len(d.Prewarm.Prepared) != 0 {
			t.Fatalf("%+v: measured %d, prepared %d", tc, len(d.Measures), len(d.Prewarm.Prepared))
		}
		if n := len(d.placement.fixedOrder); n != MeasuresPerFrame+1 || d.placement.fixedScanned != tc.moving+n {
			t.Fatalf("%+v: indexed %d future fixed rows after scanning %d entrances", tc, n, d.placement.fixedScanned)
		}
		for _, index := range d.placement.moving {
			if len(index.clearAt) > tc.moving {
				t.Fatalf("%+v: allocated %d moving buckets before a fixed burst", tc, len(index.clearAt))
			}
		}
		for j, b := range d.placement.boxes[tc.moving:] {
			if (b.End != 0) != (j < MeasuresPerFrame) {
				t.Fatalf("%+v: fixed slot %d was reserved incorrectly", tc, j)
			}
		}
		t.Logf("at %d ms, %d moving and %d future fixed labels: %d reserved, %d distinct future measurements", tc.at, tc.moving, len(rows)-tc.moving, MeasuresPerFrame, len(d.Measures)-1)
	}
}

type timedComment struct {
	Body     string
	VposMs   int64
	Commands []string
}

func makeDanmakuCues(rows []timedComment) []Cue {
	return Cues(rows, func(row *timedComment) (string, int64, []string) { return row.Body, row.VposMs, row.Commands })
}
func benchmarkCues(long, unique bool) []Cue {
	comments := make([]timedComment, 720)
	for i := range comments {
		body := fmt.Sprintf("弾幕 %d　テスト！", i%47)
		if long && i%3 == 0 {
			body = strings.Repeat("長いコメント ABC ", 19)
		}
		var commands []string
		switch i % 13 {
		case 0:
			body += "\n   歌詞"
			commands = []string{"ue", "big", "red"}
		case 1:
			commands = []string{"shita", "black"}
		case 2:
			commands = []string{"small", "marineblue"}
		}
		if unique {
			body = fmt.Sprintf("%s #%d", body, i)
		}
		comments[i] = timedComment{Body: body, VposMs: int64(i * 25), Commands: commands}
	}
	return makeDanmakuCues(comments)
}

func TestOverlaySameLengthRefilterAndLayoutReuse(t *testing.T) {
	rows := make([]timedComment, 1100)
	for i := range rows {
		rows[i] = timedComment{Body: fmt.Sprint("item ", i), VposMs: 1000}
	}
	all := makeDanmakuCues(rows)
	cues := all[1:]
	var d Overlay
	ms := int64(1700)
	rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 640, H: 360}, cues, ms, nil) }, ui.RecorderOptions{Width: 640, Height: 360})
	defer rec.Close()
	rec.Frame(0)
	checkLiveCues(t, cues, ms, d.Active)
	saved := d.Layouts[0]
	if saved == (ui.LabelLayout{}) {
		t.Fatal("missing layout")
	}
	ms = 1500
	rec.Frame(time.Second)
	if d.Layouts[0] != saved || len(d.held) != 0 {
		t.Fatal("rebuilt the unchanged paint list on a short backward seek")
	}
	d.RebuildActive()
	ms = 1700
	rec.Frame(1500 * time.Millisecond)
	if d.Layouts[0] != saved || len(d.held) != 0 {
		t.Fatal("rebuilt the unchanged paint list on a short forward seek")
	}
	cues = all[:len(all)-1]
	d.Refilter()
	rec.Frame(2 * time.Second)
	checkLiveCues(t, cues, ms, d.Active)
	if d.Layouts[1] != saved || d.Active[1].Index != 1 || d.placement.boxes[1].Row != 1 {
		t.Fatal("did not rebuild using original row IDs")
	}
	for _, l := range d.held {
		if l != (ui.LabelLayout{}) {
			t.Fatal("scratch retained expired layouts")
		}
	}
}

func TestOverlayShortSeek(t *testing.T) {
	cues := makeDanmakuCues([]timedComment{
		{Body: "先行", VposMs: 1000},
		{Body: "上", VposMs: 100, Commands: []string{"ue"}},
		{Body: "後続", VposMs: 1600},
		{Body: "下", VposMs: 900, Commands: []string{"shita"}},
	})
	var d Overlay
	var ms int64
	var start *StartMetrics
	r := ui.Rect{W: 640, H: 360}
	rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cues, ms, start) }, ui.RecorderOptions{Width: 640, Height: 360})
	defer rec.Close()
	frame := time.Duration(0)
	draw := func(at int64) {
		t.Helper()
		ms = at
		rec.Frame(frame)
		frame += time.Second / 60
		checkLiveCues(t, cues, ms, d.Active)
		if len(d.Layouts) != len(d.Active) || d.Next != firstEntrance(cues, ms+1) || d.LayoutDirty {
			t.Fatalf("at %d: %d active, %d layouts, next %d, dirty %t", ms, len(d.Active), len(d.Layouts), d.Next, d.LayoutDirty)
		}
		for _, label := range d.Active {
			if d.nextExpiry > label.End || d.nextExpiry <= ms {
				t.Fatalf("at %d: invalid next expiry %d", ms, d.nextExpiry)
			}
		}
	}
	draw(950)
	want := slices.Clone(d.Active)
	active, layouts := d.Active, d.Layouts
	first := layouts[0]
	draw(600)
	d.RebuildActive()
	draw(99)
	if d.nextExpiry != 4000 || d.Layouts[0] != first {
		t.Fatal("lost retained layout or kept a trimmed fixed label's earlier expiry")
	}
	for i := 1; i < len(active); i++ {
		if active[i] != (Label{}) || layouts[i] != (ui.LabelLayout{}) {
			t.Fatalf("trimmed row %d still holds text or layout", i)
		}
	}
	d.RebuildActive()
	draw(950)
	if !slices.Equal(want, d.Active) {
		t.Fatal("replaying the trimmed suffix changed placement")
	}
	draw(3100)
	draw(3099) // Restore the fixed label that expired between two live moving labels.
	draw(4300)
	draw(950)
	if !slices.Equal(want, d.Active) {
		t.Fatal("failed to restore expired labels")
	}
	key := cues[0].MeasureKey()
	start = &StartMetrics{ThroughMS: 950, Entries: map[MeasureKey]Metrics{key: d.Measures[key]}}
	d.RebuildActive()
	draw(950)
	if len(start.Entries) != 0 {
		t.Fatal("skipped pending start measurements")
	}
	cues = nil
	d.InvalidateLayout()
	draw(0)
}

func TestPackedLayoutsAcrossSparseRefilter(t *testing.T) {
	cs := make([]Cue, 600)
	for i := range cs {
		cs[i] = movieCue(Scroll, 0)
		cs[i].Body = strings.Repeat("long label ", 12) + strconv.Itoa(i)
		cs[i].Row = uint16(12000 + 5*i)
	}
	var d Overlay
	r := ui.Rect{W: 640, H: 360}
	ms := int64(500)
	rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cs, ms, nil) }, ui.RecorderOptions{Width: 640, Height: 360})
	defer rec.Close()
	rec.Frame(0)
	saved := d.Layouts[123]
	cs = cs[17:]
	d.Refilter()
	rec.Frame(time.Second)
	if d.Layouts[106] != saved || len(d.held) != len(cs)+17 || cap(d.held) > 2*len(cs) {
		t.Fatal("lost sparse layout or used raw row as pointer index")
	}
	for _, i := range d.heldRows {
		if i != 0 {
			t.Fatal("stale row mapping")
		}
	}
	for _, l := range d.held {
		if l != (ui.LabelLayout{}) {
			t.Fatal("stale layout reference")
		}
	}
	d.SetFontSize(40)
	rec.Frame(2 * time.Second)
	if d.Layouts[106] == saved || d.Active[106].FontSize != 40 {
		t.Fatal("font change reused old geometry")
	}
	d.InvalidateLayout()
	if d.liveLayouts(ms) != nil {
		t.Fatal("reused invalidated layouts")
	}
}
