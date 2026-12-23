package danmaku

import (
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// VideoClock is the read-only subset of a *ui.VideoPlayer used by DrawVideo.
// Position must sample media time without advancing the decoder.
type VideoClock interface {
	Position() time.Duration
	Rate() float64
	Playing() bool
	Buffering() bool
	Ready() bool
	Preparing() bool
}

var _ VideoClock = (*ui.VideoPlayer)(nil)

type videoFrames struct {
	clock     VideoClock
	cues      []Cue
	start     *StartMetrics
	rect      ui.Rect
	limit     int
	rate      float64
	running   bool
	due       time.Time
	sampledAt time.Time
	moving    bool
	sampled   bool
}

// StopVideo drops the retained clock and cues. Call when hiding or detaching
// the overlay. A new view without DrawVideo also stops repaint requests.
func (d *Overlay) StopVideo() {
	if d.video.clock != nil && d.Prewarm.batch != nil {
		d.Prewarm.Reset()
	}
	d.video = videoFrames{}
}

// DrawVideo binds a live video clock to a single paint layer. A non-positive
// maxFPS follows display refresh. A positive value caps motion independently
// of playback rate, including when other controls rebuild the view more often.
// Use RebuildActive for seeks and InvalidateLayout for a new source as for Draw.
// Bounded lookahead runs here too. Do not call PrepareFrame separately.
// The return value is the media time sampled for this build (zero without a
// ready clock). Use it for playback controls to avoid sampling twice. Last
// remains the displayed position, which can lag this time under a cap.
func (d *Overlay) DrawVideo(ctx *ui.Context, r ui.Rect, cues []Cue, clock VideoClock, maxFPS int, start *StartMetrics) time.Duration {
	oldScale := d.Prewarm.Scale
	if clock == nil || !clock.Ready() || clock.Preparing() {
		d.StopVideo()
		return 0
	}
	at := clock.Position()
	if len(cues) == 0 || !d.bind(ctx, r) {
		d.StopVideo()
		return at
	}
	v := &d.video
	if v.limit != maxFPS || v.rect != r || v.clock == nil || d.LayoutDirty || oldScale != d.Prewarm.Scale {
		v.due = time.Time{}
	}
	v.clock, v.cues, v.start, v.rect, v.limit = clock, cues, start, r, maxFPS
	d.sampleVideo(ctx.Now(), at.Milliseconds())
	if d.drawVideo == nil {
		d.drawVideo = d.paintVideo
	}
	// Keep a layer even in an empty gap. A painter timer can then show
	// the next cue without needing a view build or a new video picture.
	ui.Box(ctx).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).IgnoreInput(true).AccessHidden(true).Draw(d.drawVideo)
	return at
}

// sampleVideo updates Last and the hit list together. Only the sampling
// deadline uses wall time. Never integrate position from a wall-clock delta.
func (d *Overlay) sampleVideo(now time.Time, ms int64) {
	v := &d.video
	v.sampledAt = now
	rate := v.clock.Rate()
	playing := v.clock.Playing() && !v.clock.Buffering() && rate > 0
	if playing != v.running || rate != v.rate || ms < d.Last || !playing {
		v.due = time.Time{}
	}
	if v.sampled && v.rate != rate {
		d.Prewarm.Reset()
	}
	v.running, v.rate = playing, rate
	if playing && !v.due.IsZero() && now.Before(v.due) {
		return
	}
	d.Prewarm.drawFrame = now
	// Avoid rescanning a dense wall of fixed captions on every video build.
	changed := !v.sampled || d.LayoutDirty || d.Width != v.rect.W || d.Height != v.rect.H ||
		ms < d.Last || len(d.Active) != 0 && ms >= d.nextExpiry ||
		d.Next < len(v.cues) && ms >= v.cues[d.Next].Start
	d.advance(v.rect, v.cues, ms, v.start)
	if changed {
		v.sampled = true
		v.moving = false
		for i := range d.Active {
			if d.Active[i].Style.Position == Scroll {
				v.moving = true
				break
			}
		}
	}
	if !playing || !v.moving || v.limit <= 0 {
		v.due = time.Time{}
		return
	}
	period := time.Second / time.Duration(min(v.limit, 1000))
	// Preserve the phase across late callbacks without catching up missed
	// frames in a loop. Unrelated video builds never postpone a deadline.
	if v.due.IsZero() {
		v.due = now
	}
	v.due = now.Add(period - now.Sub(v.due)%period)
}

func (d *Overlay) paintVideo(p *ui.Painter, bounds ui.Rect) {
	v := &d.video
	if v.clock == nil || !v.clock.Ready() || v.clock.Preparing() {
		return
	}
	now := p.Now()
	if now != v.sampledAt {
		d.sampleVideo(now, v.clock.Position().Milliseconds())
	}
	if len(d.Active) > 0 {
		d.paint(p, bounds)
	}
	if !v.running {
		return
	}
	d.PrepareFrame(v.rect, p.Scale(), v.cues, d.Last, now, d.Prewarm.Revision, v.start)
	if v.moving {
		if v.limit <= 0 {
			p.AnimationFrame()
		} else {
			p.After(v.due.Sub(now))
		}
		return
	}
	// Fixed captions require just one wake at the next media boundary.
	// Re-read the clock there even if playback stalled or the timer was early.
	if len(d.Active) == 0 && d.Next == len(v.cues) {
		return
	}
	next := d.nextExpiry
	if d.Next < len(v.cues) && (len(d.Active) == 0 || v.cues[d.Next].Start < next) {
		next = v.cues[d.Next].Start
	}
	delay := float64(next-d.Last) * float64(time.Millisecond) / v.rate
	p.After(time.Duration(max(float64(time.Millisecond), min(delay, float64(time.Hour)))))
}
