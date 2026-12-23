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
)

// Prepared dimensions are kept separate from the normal cache until the
// corresponding text is drawn. They are owned by the window's UI thread.
type Lookahead struct {
	drawFrame time.Time
	scanned   int // first cue whose dimensions may still be missing
	Scale     float32
	Frame     time.Time
	Revision  uint64
	Prepared  map[MeasureKey]Metrics
}

func (p *Lookahead) Reset() {
	clear(p.Prepared)
	p.scanned = 0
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
	next := max(d.Next, p.scanned)
	if next >= len(cues) || next >= d.Next+ScanLimit || len(p.Prepared) >= PreparedLimit || cues[next].Start-ms > d.lookaheadMS() {
		return
	}
	deadline := time.Now().Add(measureBudget)
	d.PrepareUpcoming(cues, ms, func() bool { return time.Now().Before(deadline) }, start)
}

// PrepareUpcoming permits a caller-supplied time budget in addition to
// the scan and measurement limits. Normally use PrepareFrame.
func (d *Overlay) PrepareUpcoming(cues []Cue, ms int64, withinBudget func() bool, start *StartMetrics) {
	if d.LayoutDirty || d.Last != ms {
		return
	}
	p := &d.Prewarm
	p.scanned = max(d.Next, p.scanned)
	for i, added := p.scanned, 0; i < min(len(cues), d.Next+ScanLimit) &&
		added < MeasuresPerFrame && len(p.Prepared) < PreparedLimit; i++ {
		cue := cues[i]
		if cue.Start <= ms || cue.Start-ms > d.lookaheadMS() || !withinBudget() {
			break
		}
		key := cue.MeasureKey()
		// Start metrics can be canceled before promotion. Only advance
		// past a contiguous prefix owned by the two viewport caches.
		if _, ok := d.startMeasure(start, cue, key); ok {
			continue
		}
		if i == p.scanned {
			p.scanned = i + 1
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
