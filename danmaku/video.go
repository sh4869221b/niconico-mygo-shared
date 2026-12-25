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
	sampledAt time.Time
	frameSchedule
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
	v.configure(maxFPS, v.rect != r || v.clock == nil || d.LayoutDirty || oldScale != d.Prewarm.Scale)
	v.clock, v.cues, v.start, v.rect = clock, cues, start, r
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
	if v.sampled && v.rate != rate {
		d.Prewarm.Reset()
	}
	if !v.shouldAdvance(now, rate, playing, ms < d.Last) {
		return
	}
	d.Prewarm.drawFrame = now
	changed := d.advance(v.rect, v.cues, ms, v.start)
	// Only inspect motion when the active set may have changed. A wall
	// of fixed captions can stay on screen for many unrelated UI builds.
	if changed || !v.sampled {
		v.moving = false
		for i := range d.Active {
			if d.Active[i].Style.Position == Scroll {
				v.moving = true
				break
			}
		}
	}
	v.recordSample(now)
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
	until, pending := d.untilChange(v.cues)
	delay, wake := v.nextWake(now, until, pending)
	if !wake {
		return
	}
	if delay == 0 {
		p.AnimationFrame()
	} else {
		p.After(delay)
	}
}
