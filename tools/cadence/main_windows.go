package main

import (
	"encoding/json"
	"fmt"
	"github.com/sh4869221b/niconico-mygo-shared/danmaku"
	"github.com/sh4869221b/niconico-mygo-shared/mygo"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui/video"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type row struct {
	Body string
	At   int64
	Cmd  []string
}

func rows(mode string) []danmaku.Cue {
	list := []row{{"ABC", 1000, []string{"#39c17f"}}, {"ABC", 5000, []string{"#39c17f"}}}
	step, burst := 200, 0
	switch mode {
	case "M":
		step, burst = 25, 50
	case "P":
		step, burst = 50, 0
	case "H":
		step, burst = 10, 250
	case "X":
		step, burst = 10, 1500
	case "R":
		step, burst = 10, 1500
	case "J":
		step, burst = 200, 160
	case "W":
		step, burst = 200, 640
	case "U":
		step, burst = 10, 1500
	case "F":
		step, burst = 10, 4200
	}
	for i := 0; i < 8000/step+burst; i++ {
		at := int64(i * step)
		if i >= 8000/step {
			at = 3100
		}
		body := fmt.Sprintf("弾幕 %05d A", i)
		var commands []string
		if i%13 == 0 {
			commands = []string{"ue", "big", "blue"}
			body += "\n空へ"
		}
		if i%13 == 1 {
			commands = []string{"shita", "small"}
		}
		if i%7 == 1 {
			body = fmt.Sprintf("テスト %04d 歌詞　🎵", i)
		}
		if mode == "J" && i >= 8000/step {
			at = 2100
			commands = []string{[]string{"ue", "shita"}[i%2]}
			body = strings.Repeat("花月雪星", 25)
		}
		if mode == "W" && i >= 8000/step {
			at = 2100
			commands = []string{[]string{"ue", "shita"}[i%2]}
			body = fmt.Sprintf("左%d", i%8) + strings.Repeat("　", 78) + "右"
		}
		if (mode == "F" || mode == "U") && i >= 8000/step {
			at = 2100
			commands = []string{"ue"}
			body = fmt.Sprintf("弾幕 %04d", i)
		}
		if mode == "R" && i >= 8000/step {
			at = 2100
			commands = []string{"ue"}
			body = fmt.Sprintf("弾幕 %04d", i%5)
		}
		list = append(list, row{body, at, commands})
	}
	return danmaku.Cues(list, func(r *row) (string, int64, []string) { return r.Body, r.At, r.Cmd })
}

type point struct {
	NativeRate, DefaultRate          float64
	NativePaused, Seeking, Preparing bool
	NativeReady                      uintptr
	CallingQPC, ReturnQPC, Freq      int64
	Start, Requested, Built, Submit  int64
	Hz, Width, LabelWidth, X, Glyph  float32
	Media, PTS                       int64
	Rate                             float64
	Buffer                           bool
	Count, Glyphs                    int
	Last, Shown, Refresh, Sync       uint32
	QPC                              int64
	CountHR, StatsHR                 uint32
}

var sysClock = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
var freq = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency")

func counter(proc *syscall.LazyProc) int64 {
	var result int64
	proc.Call(uintptr(unsafe.Pointer(&result)))
	return result
}
func main() {
	if os.Getenv("CADENCE_BARRIER") == "1" {
		var signal [1]byte
		os.Stdin.Read(signal[:])
	}
	frequency := counter(freq)
	rate, err := strconv.ParseFloat(os.Args[2], 64)
	mode := os.Args[4]
	video.MotionMode = mode
	if err != nil {
		panic(err)
	}
	cues := rows(os.Args[3])
	records := make([]point, 0, 2000)
	epoch := time.Now()
	var last *point
	var active *ui.VideoPlayer
	var quit bool
	var fail error
	stop := func() {
		if !quit {
			quit = true
			go mygo.RunOnMain(func() { mygo.App.Quit() })
		}
	}
	mygo.App.SetName("Shared overlay timing")
	mygo.App.WhenReady(func() {
		stream, e := video.Open(os.Args[1])
		if e != nil {
			fail = e
			stop()
			return
		}
		active = stream
		stream.SetVolume(0)
		if mode != "direct" && mode != "playing" {
			stream.PrepareStart(0)
		}
		var overlay danmaku.Overlay
		var lastPTS int64 = -1
		video.SetMeasure58Trace(func(event map[string]any) {
			if event["event"] == "mf-frame" {
				if pts, ok := event["pts_100ns"].(int64); ok {
					lastPTS = 100 * pts
				}
			}
		})
		ui.MotionBuilt = func(t time.Time, x float32, n int) {
			if last != nil {
				last.Built = t.Sub(epoch).Nanoseconds()
				last.Glyph = x
				last.Glyphs = n
			}
		}
		ui.MotionCalling(func() {
			if last != nil {
				last.CallingQPC = counter(sysClock)
				last.Freq = frequency
			}
		})
		ui.ObserveMotion(func(t time.Time, count, shown, refresh, sync uint32, qpc int64, cErr, sErr uint32) {
			if last != nil {
				last.ReturnQPC = counter(sysClock)
				last.Submit = t.Sub(epoch).Nanoseconds()
				last.Last, last.Shown, last.Refresh, last.Sync = count, shown, refresh, sync
				last.QPC, last.CountHR, last.StatsHR = qpc, cErr, sErr
			}
		})
		initialized := false
		mygo.NewWindow(mygo.WindowOptions{Title: "Comment timing", Width: 960, Height: 540, Content: ui.View(func(c *ui.Context) {
			if quit {
				return
			}
			last = nil
			start := time.Since(epoch).Nanoseconds()
			view := ui.Video(c, stream).Fill().Fit(ui.Contain).Background(ui.RGB(0, 0, 0))
			if stream.Err() != nil {
				fail = stream.Err()
				stop()
				return
			}
			if !stream.Ready() {
				return
			}
			if !initialized && ((mode == "direct" || mode == "pref") ||
				((mode == "playing" || mode == "later" || mode == "both" || mode == "default" || mode == "before" || mode == "twice" || mode == "plain" || mode == "noquery" || mode == "set" || mode == "aftercheck" || mode == "current" || mode == "three") && stream.Position() >= 750*time.Millisecond) ||
				(mode == "after" && !stream.Preparing())) {

				if mode == "set" {
					stream.SetRate(rate)
				} else {
					if err := stream.TrySetRate(rate); err != nil {
						fail = err
						stop()
						return
					}
					if mode == "pref" || mode == "both" {
						stream.SetRate(rate)
					}
				}
				initialized = true
			}
			r := ui.Rect{}
			r.W, r.H = c.Size()
			p := stream.Position()
			ms := p.Milliseconds()
			delay, hz := c.MotionRequest()
			records = append(records, point{NativeRate: video.MotionRate, DefaultRate: video.MotionDefaultRate, NativePaused: video.MotionPaused, Seeking: video.MotionSeeking, NativeReady: video.MotionReady, Preparing: stream.Preparing(), Start: start, Requested: int64(delay), Hz: hz, Width: r.W, Media: int64(p), PTS: lastPTS, Rate: stream.Rate(), Buffer: stream.Buffering(), Glyph: -10000, X: -10000})
			last = &records[len(records)-1]
			if mode == "plain" {
				if p >= 4500*time.Millisecond {
					stop()
				}
				return
			}
			overlay.Draw(c, r, cues, ms, nil)
			last.Count = len(overlay.Active)
			for i := range overlay.Active {
				a := &overlay.Active[i]
				if a.Body == "ABC" {
					last.X = a.Box.X(ms, r.W)
					last.LabelWidth = a.Width
					break
				}
			}
			rev, now := overlay.Prewarm.Revision, c.Now()
			view.DrawOver(func(p *ui.Painter, _ ui.Rect) {
				if stream.Playing() && !stream.Buffering() {
					overlay.PrepareFrame(r, p.Scale(), cues, ms, now, rev, nil)
				}
			})
			if p >= 4500*time.Millisecond || len(records) > 1800 {
				stop()
			}
		})})
		time.AfterFunc(8*time.Second, func() { mygo.RunOnMain(stop) })
	})
	if e := mygo.App.Run(); e != nil {
		fail = e
	}
	video.SetMeasure58Trace(nil)
	ui.MotionBuilt = nil
	ui.MotionCalling(nil)
	ui.ObserveMotion(nil)
	if active != nil {
		active.Close()
	}
	if video.MotionStatus != 0 {
		fmt.Fprintf(os.Stderr, "default %08x ", video.MotionStatus)
	}
	if fail != nil {
		fmt.Fprintln(os.Stderr, "playback:", fail)
	}
	if err := json.NewEncoder(os.Stdout).Encode(records); err != nil {
		panic(err)
	}
}
