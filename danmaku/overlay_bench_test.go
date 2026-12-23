package danmaku

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// Record the first frame of a long caption burst. Report both the
// emitted glyphs and the scene capacity retained after painting.
func BenchmarkFixedBurst(b *testing.B) {
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"Repeated", 800}, {"Unique", 800}, {"Multiline", 256},
		{"Small", 32}, {"SmallMultiline", 32}, {"Spaced", 15000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := make([]timedComment, tc.count)
			for i := range rows {
				body := strings.Repeat("あいうえお", 46)
				switch tc.name {
				case "Spaced":
					body = "左" + strings.Repeat("　", 78) + "右"
				case "Unique":
					body = strings.Repeat("長いコメント", 39) + fmt.Sprintf("%04d", i)
				case "Multiline", "SmallMultiline":
					body = strings.Repeat(fmt.Sprintf("歌詞パート %04d　空を越えて\n", i), 5) + "　続く"
				}
				rows[i] = timedComment{Body: body, Commands: []string{[]string{"ue", "shita"}[i%2]}}
			}
			benchmarkBurstFrame(b, rows)
		})
	}
}

func benchmarkBurstFrame(b *testing.B, rows []timedComment) {
	cues := makeDanmakuCues(rows)
	b.ReportAllocs()
	var glyphs, capacity int
	for b.Loop() {
		b.StopTimer()
		var d Overlay
		rec := ui.NewRecorder(func(c *ui.Context) {
			d.Draw(c, ui.Rect{W: 960, H: 540}, cues, 700, nil)
		}, ui.RecorderOptions{Width: 960, Height: 540})
		b.StartTimer()
		frame := rec.Frame(0)
		b.StopTimer()
		glyphs, capacity = len(frame.Glyphs), cap(frame.Glyphs)
		rec.Close()
		if len(d.Active) != len(rows) || glyphs == 0 {
			b.Fatal("empty or incomplete burst")
		}
		b.StartTimer()
	}
	b.ReportMetric(float64(glyphs), "glyphs")
	b.ReportMetric(float64(capacity), "capacity")
}

// First times the first frame of a fresh overlay and recorder (the process
// stays warm). Seek times only the backward step from 1700 to 1500 ms.
// Paused repeats a frame without changing media time.
func BenchmarkOverlayPaths(b *testing.B) {
	for _, count := range []int{256, 4200} {
		rows := make([]timedComment, count)
		for i := range rows {
			rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %04d", i), VposMs: 1000}
			if i%9 == 0 {
				rows[i].Commands = []string{"ue"}
			} else if i%9 == 1 {
				rows[i].Commands = []string{"shita"}
			}
		}
		cues := makeDanmakuCues(rows)
		for _, kind := range []string{"First", "Seek", "Paused"} {
			b.Run(fmt.Sprint(count, "/", kind), func(b *testing.B) {
				var d Overlay
				var ms int64 = 1700
				newRec := func() *ui.Recorder {
					return ui.NewRecorder(func(c *ui.Context) { d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
				}
				rec := newRec()
				rec.Frame(0)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if kind == "First" {
						b.StopTimer()
						rec.Close()
						d = Overlay{}
						rec = newRec()
						b.StartTimer()
					}
					if kind == "Seek" {
						b.StopTimer()
						ms = 1700
						rec.Frame(time.Duration(2*i+1) * time.Millisecond)
						ms = 1500
						b.StartTimer()
					}
					rec.Frame(time.Duration(2*i+2) * time.Millisecond)
					if len(d.Active) != count {
						b.Fatal(len(d.Active))
					}
				}
				rec.Close()
			})
		}
	}
}

// Alternate between two playback positions or two filters after warming
// both. The visible interval is small compared with the retained video.
func BenchmarkOverlayRebuild(b *testing.B) {
	rows := make([]timedComment, 15000)
	for i := range rows {
		rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %05d", i), VposMs: int64(i) * 25}
		switch i % 13 {
		case 0:
			rows[i].Commands = []string{"ue", "big"}
		case 1:
			rows[i].Commands = []string{"shita"}
		}
	}
	all := makeDanmakuCues(rows)
	for _, action := range []string{"Seek", "Refilter"} {
		b.Run(action, func(b *testing.B) {
			var d Overlay
			cues, ms := all, int64(6000)
			r := ui.Rect{W: 960, H: 540}
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cues, ms, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			frame := func(i int) {
				if action == "Seek" {
					ms = 6000 + int64(i%2)*6000
				} else {
					d.Refilter()
					cues = all[i%2:]
				}
				rec.Frame(time.Duration(i) * time.Second / 60)
			}
			frame(0)
			frame(1)
			b.ReportAllocs()
			for i := 2; b.Loop(); i++ {
				frame(i)
			}
			if len(d.Active) == 0 {
				b.Fatal("empty replay")
			}
		})
	}
}

// A small visible group precedes a large burst of future fixed captions.
// Refilter before each frame to include rebuilding the placement indexes.
func BenchmarkFixedReservation(b *testing.B) {
	for _, moving := range []int{1, 64} {
		b.Run(fmt.Sprint(moving), func(b *testing.B) {
			rows := make([]timedComment, 15000)
			for i := range rows {
				if i < moving {
					rows[i] = timedComment{Body: "流れる", VposMs: 1000}
				} else {
					rows[i] = timedComment{Body: "固定テキスト", VposMs: 2400, Commands: []string{"ue"}}
				}
			}
			cues := makeDanmakuCues(rows)
			var d Overlay
			r := ui.Rect{W: 960, H: 540}
			rec := ui.NewRecorder(func(c *ui.Context) { d.Draw(c, r, cues, 0, nil) }, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			rec.Frame(0)
			b.ReportAllocs()
			for i := 1; b.Loop(); i++ {
				d.Refilter()
				rec.Frame(time.Duration(i) * time.Second / 60)
			}
			if len(d.Active) != moving {
				b.Fatal(len(d.Active))
			}
		})
	}
}

// Redraw the same captions after layout, glyph images and scene storage
// have warmed up. Include short captions as a control for the common path.
func BenchmarkFixedRedraw(b *testing.B) {
	for _, tc := range []struct {
		name, body string
		kinds      int
	}{
		{"Short", "短いコメント", 0},
		{"Spaced", "左" + strings.Repeat("　", 78) + "右", 0},
		{"Wide", strings.Repeat("花月雪星", 25), 0},
		{"Lyrics", strings.Repeat("夏の空と夜風の音を聞いた\n", 6) + "終", 0},
		// The same 1,500 positions with five texts or all distinct texts.
		{"Repeated", "", 5}, {"Distinct", "", 1500},
	} {
		b.Run(tc.name, func(b *testing.B) {
			count := 160
			if tc.kinds > 0 {
				count = 1500
			}
			rows := make([]timedComment, count)
			for i := range rows {
				if tc.kinds > 0 {
					rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %04d", i%tc.kinds), VposMs: 1000, Commands: []string{"ue"}}
					continue
				}
				rows[i] = timedComment{Body: tc.body, VposMs: 1000, Commands: []string{[]string{"ue", "shita"}[i%2]}}
			}
			cues := makeDanmakuCues(rows)
			var d Overlay
			rec := ui.NewRecorder(func(c *ui.Context) {
				d.Draw(c, ui.Rect{W: 960, H: 540}, cues, 1700, nil)
			}, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			if len(rec.Frame(0).Glyphs) == 0 || len(d.Active) != len(rows) {
				b.Fatal("empty or incomplete burst")
			}
			b.ReportAllocs()
			var glyphs int
			for i := 1; b.Loop(); i++ {
				glyphs = len(rec.Frame(time.Duration(i) * time.Second / 60).Glyphs)
			}
			b.ReportMetric(float64(glyphs), "glyphs")
		})
	}
}

// Record a second wave of scrolling comments over an already busy
// viewport. At 2x, each of the 60 frames advances the media by 1/30 s.
func BenchmarkScrollingBurst(b *testing.B) {
	benchmarkScrollingBurst(b, 0)
}

// Fixed rows with the same timestamp enter halfway through the replay.
func BenchmarkMixedBurst(b *testing.B) {
	benchmarkScrollingBurst(b, 39)
}

func benchmarkScrollingBurst(b *testing.B, fixed int) {
	const older, incoming = 256, 250
	rows := make([]timedComment, older+incoming+fixed)
	for i := range rows {
		at := int64(1200)
		if i >= older {
			at = 3100
		}
		rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %05d A", i), VposMs: at}
		if i >= older+incoming {
			rows[i].Commands = []string{[]string{"ue", "shita"}[i%2]}
		}
	}
	cues := makeDanmakuCues(rows)
	b.ReportAllocs()
	var glyphs, growths int
	for b.Loop() {
		b.StopTimer()
		var d Overlay
		ms := int64(1800)
		rec := ui.NewRecorder(func(c *ui.Context) {
			d.Draw(c, ui.Rect{W: 1280, H: 720}, cues, ms, nil)
		}, ui.RecorderOptions{Width: 1280, Height: 720})
		capacity := cap(rec.Frame(0).Glyphs)
		glyphs, growths = 0, 0
		b.StartTimer()
		for i := 0; i < 60; i++ {
			ms = 2100 + int64(i)*1000/30
			f := rec.Frame(time.Duration(i+1) * time.Second / 60)
			if cap(f.Glyphs) > capacity {
				growths++
				capacity = cap(f.Glyphs)
			}
			glyphs += len(f.Glyphs)
		}
		b.StopTimer()
		rec.Close()
		if len(d.Active) != len(rows) || glyphs == 0 {
			b.Fatal("empty or incomplete burst")
		}
		b.StartTimer()
	}
	b.ReportMetric(float64(glyphs), "glyphs")
	b.ReportMetric(float64(growths), "growths")
}

// Record a scrolling burst as its first letters enter the viewport.
// Keep the spacing in layout and report the retained scene capacity.
func BenchmarkScrollingArt(b *testing.B) {
	for _, count := range []int{1500, 15000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			body := "左" + strings.Repeat("　", 78) + "右"
			rows := make([]timedComment, count)
			for i := range rows {
				rows[i] = timedComment{Body: body, VposMs: 1000}
			}
			benchmarkBurstFrame(b, rows)
		})
	}
}

// Advance the media clock at twice real time on a 60 Hz recorder. All
// labels stay visible, including columns with no duplicate positions.
func BenchmarkScrollingRedraw(b *testing.B) {
	for _, tc := range []struct {
		name                  string
		count, kinds, perTick int
	}{
		{"Single", 160, 1, 160},
		{"Repeated", 1500, 5, 1500},
		{"Distinct", 1500, 1500, 1500},
		{"Staggered", 640, 1, 50},
		{"Scattered", 640, 1, 9},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := make([]timedComment, tc.count)
			for i := range rows {
				rows[i] = timedComment{Body: fmt.Sprintf("弾幕 %04d", i%tc.kinds), VposMs: 3100 + int64(i/tc.perTick)*10}
			}
			cues := makeDanmakuCues(rows)
			var d Overlay
			var ms int64 = 3950
			rec := ui.NewRecorder(func(c *ui.Context) {
				d.Draw(c, ui.Rect{W: 960, H: 540}, cues, ms, nil)
			}, ui.RecorderOptions{Width: 960, Height: 540})
			defer rec.Close()
			first := len(rec.Frame(0).Glyphs)
			if first == 0 || len(d.Active) != tc.count {
				b.Fatal("incomplete wave")
			}
			b.ReportAllocs()
			var glyphs int64
			for i := 1; b.Loop(); i++ {
				ms = 3950 + int64(i%60)*2000/60
				glyphs += int64(len(rec.Frame(time.Duration(i) * time.Second / 60).Glyphs))
			}
			b.ReportMetric(float64(glyphs)/float64(b.N), "glyphs/op")
		})
	}
}

// One operation is a replay. Only Recorder.Frame is timed. Recorder does
// a full view build and paints the scene, without a decoder, GPU or present.
type replayCase struct {
	name                         string
	total, live, hz, rate, width int
}

var replayCases = []replayCase{
	{"short", 1000, 50, 30, 1, 1920},
	{"long", 5000, 250, 60, 2, 1920},
	{"repeat", 15000, 1000, 120, 2, 1920},
	{"mixed", 15000, 1000, 60, 2, 1920},
	{"art", 5000, 250, 200, 3, 3840},
	{"gap", 1000, 96, 30, 2, 1920},
	{"wave", 5000, 500, 60, 2, 1920},
	{"pause", 1000, 50, 60, 2, 1920},
	{"seek", 15000, 1000, 60, 2, 1920},
	{"resize", 5000, 250, 60, 2, 3840},
}

func (tc replayCase) stream() []Cue {
	cs := make([]Cue, tc.total)
	for i := range cs {
		at := int64(i) * ScrollLifetime / int64(tc.live)
		pos := Scroll
		if tc.name == "mixed" && i%10 < 2 {
			pos = []Position{Top, Bottom}[i%10]
		}
		if tc.name == "wave" || tc.name == "gap" {
			at = 6000 + int64(i/tc.live)*5000
		}
		c := movieCue(pos, at)
		c.Row = uint16(i)
		c.Body = fmt.Sprintf("弾幕%05d", i)
		switch tc.name {
		case "long", "gap":
			c.Body += strings.Repeat("流れるコメント", 10)
		case "repeat":
			c.Body = "わこつ"
		case "art":
			c.Body += "　　★　　★\n　　╰──╯"
		}
		cs[i] = c
	}
	return cs
}

func BenchmarkContinuous(b *testing.B) {
	for _, tc := range replayCases {
		b.Run(tc.name, func(b *testing.B) {
			cs := tc.stream()
			const frames = 180
			var samples []time.Duration
			var elapsed time.Duration
			var alloc uint64
			var hits, miss, over int
			var q placementQuality
			for b.Loop() {
				b.StopTimer()
				r := ui.Rect{W: float32(tc.width), H: float32(tc.width) * 9 / 16}
				var d Overlay
				clock := testClock{rate: float64(tc.rate)}
				rec := ui.NewRecorder(func(ctx *ui.Context) {
					d.DrawVideo(ctx, r, cs, &clock, 0, nil)
				}, ui.RecorderOptions{Width: tc.width, Height: int(r.H), FrameRate: float64(tc.hz)})
				tick := time.Second / time.Duration(tc.hz)
				base := 4 * time.Second
				if tc.name == "wave" || tc.name == "gap" {
					base = time.Second
				}
				clock.at = base
				rec.Frame(0)
				clock.stopped = tc.name == "pause"
				var before, after runtime.MemStats
				var times [frames]time.Duration
				previous := make([]Label, 0, len(cs))
				var moved int
				runtime.ReadMemStats(&before)
				b.StartTimer()
				for i := 1; i <= frames; i++ {
					wall := time.Duration(i) * tick
					if !clock.stopped {
						clock.at = base + wall*time.Duration(tc.rate)
					}
					switch tc.name {
					case "resize":
						if i%2 == 0 {
							r.W = 3840
						} else {
							r.W = 1920
						}
					case "seek":
						clock.at = time.Duration(4+i%11) * time.Second
						d.RebuildActive()
					default:
						for j := d.Next; j < len(cs) && cs[j].Start <= clock.at.Milliseconds(); j++ {
							key := cs[j].MeasureKey()
							if _, ok := d.CachedMeasure(key); ok {
								continue
							}
							if _, ok := d.Prewarm.Prepared[key]; ok {
								hits++
							} else {
								miss++
							}
						}
					}
					previous = append(previous[:0], d.Active...)
					start := time.Now()
					rec.Frame(wall)
					times[i-1] = time.Since(start)
					moved += verticalChanges(previous, d.Active)
				}
				b.StopTimer()
				runtime.ReadMemStats(&after)
				alloc += after.TotalAlloc - before.TotalAlloc
				for _, dt := range times {
					elapsed += dt
					if dt > tick {
						over++
					}
				}
				samples = append(samples, times[:]...)
				if d.Last != clock.at.Milliseconds() || len(d.Active) == 0 {
					b.Fatal(d.Last, len(d.Active))
				}
				q = qualityAt(&d, r)
				q.moved = moved
				rec.Close()
				b.StartTimer()
			}
			slices.Sort(samples)
			n := len(samples)
			b.ReportMetric(float64(elapsed.Nanoseconds())/float64(n), "ns/frame")
			b.ReportMetric(float64(samples[n-1].Nanoseconds()), "ns/max")
			b.ReportMetric(float64(samples[n-1-n/100].Nanoseconds()), "ns/p99")
			b.ReportMetric(float64(alloc)/float64(n), "B/frame")
			b.ReportMetric(float64(over)/float64(b.N), "over/replay")
			if hits+miss > 0 {
				b.ReportMetric(100*float64(hits)/float64(hits+miss), "hit%")
				b.ReportMetric(float64(miss)/float64(b.N), "miss/replay")
			}
			b.ReportMetric(q.area, "px²/last")
			b.ReportMetric(float64(q.passes), "passes/last")
			b.ReportMetric(float64(q.moved), "vertical/replay")
		})
	}
}
