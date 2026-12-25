package danmaku

import (
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

const (
	LookaheadMS      = 2500
	MeasuresPerFrame = 4
	PreparedLimit    = 96
	ScanLimit        = 128
	measureBudget    = 350 * time.Microsecond
	maxVideoMeasures = 16
	maxVideoPrepared = 512
	maxVideoScan     = 1024
)

// Prepared dimensions are kept separate from the normal cache until the
// corresponding text is drawn. They are owned by the window's UI thread.
type Lookahead struct {
	drawFrame     time.Time
	reservedFrame time.Time
	reserved      time.Duration
	reservedCount int
	scanned       int // first cue whose dimensions may still be missing
	batch         *StartMetrics
	quota         int
	Scale         float32
	Frame         time.Time
	Revision      uint64
	Prepared      map[MeasureKey]Metrics
}

func (p *Lookahead) Reset() {
	clear(p.Prepared)
	p.scanned = 0
	p.batch = nil
	p.quota = 0
	p.Revision++
}

func (p *Lookahead) SetScale(scale float32) bool {
	if p.Scale == scale {
		return false
	}
	p.Reset()
	p.Scale = scale
	return true
}

// PrepareFrame runs bounded lookahead after drawing. Capture Prewarm.Revision
// and frame time during Draw so stale paint callbacks do no work.
func (d *Overlay) PrepareFrame(r ui.Rect, scale float32, cues []Cue, ms int64, frame time.Time, revision uint64, start *StartMetrics) {
	p := &d.Prewarm
	if revision != p.Revision || frame == p.Frame {
		return
	}
	p.Frame = frame
	if scale != p.Scale || d.Width != r.W || d.Height != r.H {
		p.Reset()
		return
	}
	if d.Next >= len(cues) || cues[d.Next].Start-ms > d.lookaheadMS() {
		return
	}
	began := time.Now()
	if p.reservedFrame == frame {
		began = began.Add(-p.reserved)
	}
	deadline := began.Add(measureBudget)
	d.PrepareUpcoming(cues, ms, func() bool { return time.Now().Before(deadline) }, start)
}

// PrepareUpcoming permits a caller-supplied time budget in addition to
// the scan and measurement limits. Normally use PrepareFrame.
func (d *Overlay) PrepareUpcoming(cues []Cue, ms int64, withinBudget func() bool, start *StartMetrics) {
	if d.LayoutDirty || d.Last != ms {
		return
	}
	p := &d.Prewarm
	if p.batch != start {
		// Start measurements belong to a cancelable batch. Its entries
		// may have allowed us to skip an otherwise uncached prefix.
		p.batch, p.scanned = start, d.Next
	}
	p.scanned = max(d.Next, p.scanned)
	window := d.lookaheadMS()
	limit, end, quota := PreparedLimit, d.Next+ScanLimit, MeasuresPerFrame
	dense := d.denseFastVideo(cues, ms)
	if dense {
		// Bound the work per pass, allowing progress past a long
		// sequence of identical or already measured text.
		limit, end, quota = maxVideoPrepared, p.scanned+maxVideoScan, max(MeasuresPerFrame, p.quota)
		if p.reservedFrame == p.drawFrame {
			quota = min(quota, maxVideoMeasures-p.reservedCount)
		}
	}
	added := 0
	for i := p.scanned; i < min(len(cues), end) &&
		added < quota && len(p.Prepared) < limit; i++ {
		cue := cues[i]
		if cue.Start <= ms || cue.Start-ms > window || !withinBudget() {
			break
		}
		key := cue.MeasureKey()
		p.scanned = i + 1
		if _, ok := d.startMeasure(start, cue, key); ok {
			continue
		}
		if _, ok := d.CachedMeasure(key); ok {
			continue
		}
		if _, ok := p.Prepared[key]; ok {
			continue
		}
		if p.Prepared == nil {
			p.Prepared = make(map[MeasureKey]Metrics)
		}
		// Shaping cannot be interrupted. The time budget limits when another
		// measurement may start, and the count cap bounds each pass.
		p.Prepared[key] = d.measureUncached(key)
		added++
	}
	// Only expand after a full quota of distinct, missing keys fit.
	// A slow shape or a sparse interval restores the ordinary ceiling.
	p.quota = MeasuresPerFrame
	if dense && quota > 0 && added == quota && withinBudget() {
		p.quota = min(maxVideoMeasures, quota*2)
	}
}

// StartMetrics contains optional precomputed metrics for the initial frames.
// The UI thread takes ownership of Entries and deletes consumed keys.
// Supply a batch for the current height, scale and font size. The overlay
// can reuse moving measurements across width changes and refits fixed text.
type StartMetrics struct {
	Entries   map[MeasureKey]Metrics
	ThroughMS int64
}

func (b *StartMetrics) Lookup(cue Cue, key MeasureKey) (Metrics, bool) {
	if b == nil || cue.Start > b.ThroughMS {
		return Metrics{}, false
	}
	m, ok := b.Entries[key]
	return m, ok
}

func (d *Overlay) startMeasure(start *StartMetrics, cue Cue, key MeasureKey) (Metrics, bool) {
	m, ok := start.Lookup(cue, key)
	if ok && key.Fixed && m.FitWidth != d.Width {
		delete(start.Entries, key)
		return Metrics{}, false
	}
	return m, ok
}

// Preserve the direct Draw and 1x window. At higher rates keep roughly
// the same wall-clock lead without changing the frame request cadence.
func (d *Overlay) lookaheadMS() int64 {
	if rate := d.video.rate; rate > 1 {
		return int64(min(3, rate) * LookaheadMS)
	}
	return LookaheadMS
}

// A long lead alone does not imply pressure. Require at least 129
// upcoming cues within one media second of each other.
func (d *Overlay) denseFastVideo(cues []Cue, ms int64) bool {
	return d.video.running && d.video.rate > 1 && d.Next+ScanLimit < len(cues) &&
		cues[d.Next+ScanLimit].Start-ms <= d.lookaheadMS() &&
		cues[d.Next+ScanLimit].Start-cues[d.Next].Start <= 1000
}

// Charge required fixed-caption geometry against the same 350µs
// allowance. Painting the other labels is not measurement time.
func (p *Lookahead) chargeReservation(began time.Time) {
	if p.reservedFrame != p.drawFrame {
		p.reservedFrame, p.reserved, p.reservedCount = p.drawFrame, 0, 0
	}
	p.reserved += time.Since(began)
	p.reservedCount++
}

// Leave prepared dimensions available until Draw admits
// the reserved caption to the paint list.
func (d *Overlay) reservationMeasure(c Cue, start *StartMetrics) Metrics {
	key := c.MeasureKey()
	if m, ok := d.CachedMeasure(key); ok {
		return m
	}
	if m, ok := d.startMeasure(start, c, key); ok {
		return m
	}
	if m, ok := d.Prewarm.Prepared[key]; ok {
		return m
	}
	// Preserve the ordinary reservation priority. In fast, dense
	// playback, let lookahead use only the remaining time and slots.
	if c.Start > d.Last {
		if d.denseFastVideo(d.video.cues, d.Last) {
			defer d.Prewarm.chargeReservation(time.Now())
		} else {
			d.Prewarm.Frame = d.Prewarm.drawFrame
		}
	}
	m, _ := d.measureWithStart(c, start)
	return m
}
