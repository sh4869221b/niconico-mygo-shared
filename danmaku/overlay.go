package danmaku

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// Box describes the measured position in viewport coordinates.
type Box struct {
	Start, End    int64
	Width, Height float32
	Y             float32
	Row           uint16 // original row, stable across seeks
}

// X is the horizontal coordinate of a scrolling label at a media millisecond.
func (c Box) X(at int64, areaWidth float32) float32 {
	return areaWidth - (areaWidth+c.Width)*float32(at-c.Start)/float32(c.End-c.Start)
}

func (c Box) left(at int64, width float32, pos Position) float32 {
	if pos == Scroll {
		return c.X(at, width)
	}
	return (width - c.Width) / 2
}

// Label is one active cue, in paint order.
type Label struct {
	Box
	Body     string
	FontSize float32
	Style    Style
	Index    int        // index in the current filtered cue list
	hitRects *[]ui.Rect // relative hit regions or the whole-label sentinel
}

// Both the batch painter and pointer hit testing use the media time of
// the displayed frame, including the moving label's clipped entrance/exit.
func (c *Label) Bounds(r ui.Rect, ms int64) ui.Rect {
	x := c.left(ms, r.W, c.Style.Position)
	if x >= r.W || x+c.Width <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: r.X + x, Y: r.Y + c.Y, W: c.Width + LabelWidthAllowance, H: c.Height}
}

// Overlay owns the UI-thread state of one video. Its zero value is ready
// for use. Do not copy it after drawing. Treat frame and cache fields as
// read-only. Use InvalidateLayout when replacing or filtering cues.
type Overlay struct {
	Width, Height float32
	FontSize      int
	// Placement and the active paint list both use media time.
	Last          int64
	nextExpiry    int64
	Next          int
	placement     placement
	checkpoints   checkpoints
	glyphEstimate int
	Active        []Label
	Layouts       []ui.LabelLayout // same order and lifetime as Active
	Measures      map[MeasureKey]Metrics
	labels        ui.TextLabels
	drawLabels    func(*ui.Painter, ui.Rect)
	video         videoFrames
	drawVideo     func(*ui.Painter, ui.Rect)
	held          []ui.LabelLayout // cleared after each rebuild
	heldRows      []uint32         // original row to packed layout slot plus one
	// A DPI transition can precede the resize notification. Preserve the
	// current positions until geometry changes, then discard the old dimensions.
	metricsScaleChanged bool
	LayoutDirty         bool
	reserveScrolling    bool
	Prewarm             Lookahead
}

// InvalidateLayout drops placements and shaped text, retaining numeric measurements.
func (d *Overlay) InvalidateLayout() {
	clear(d.Layouts)
	d.Refilter()
}

// Refilter discards placement, including priority reservations, but keeps
// live layouts indexed by their original row in the same source video.
func (d *Overlay) Refilter() {
	d.checkpoints = checkpoints{}
	// The numeric slots contain no text or layouts. Reuse their storage
	// but force restart to clear and reindex even a same-length filter.
	d.placement.resetMoving()
	d.placement = placement{boxes: d.placement.boxes[:0], moving: d.placement.moving}
	d.RebuildActive()
}

// RebuildActive signals a seek within an unchanged stream.
func (d *Overlay) RebuildActive() {
	d.StopVideo()
	d.Prewarm.Reset()
	d.reserveScrolling = false
	d.LayoutDirty = true
}

// SetFontSize invalidates cached measurements only on effective size changes.
func (d *Overlay) SetFontSize(size int) {
	if EffectiveFontSize(d.FontSize) == EffectiveFontSize(size) {
		return
	}
	d.FontSize = size
	clear(d.Measures)
	d.InvalidateLayout()
}

// Draw paints cues in stable entrance order at media time ms.
// Use a stable list from Cues, with any filtering preserving order and row IDs.
// Pass nil for start when no background measurements are available.
func (d *Overlay) Draw(ctx *ui.Context, r ui.Rect, comments []Cue, ms int64, start *StartMetrics) {
	d.StopVideo()
	if !d.bind(ctx, r) {
		return
	}
	d.advance(r, comments, ms, start)
	if len(d.Active) == 0 {
		return
	}
	// Paint the labels as a group. The player handles their input separately
	// without building one UI node per cue.
	if d.drawLabels == nil {
		d.drawLabels = d.paint
	}
	ui.Box(ctx).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).IgnoreInput(true).AccessHidden(true).Draw(d.drawLabels)
}

func (d *Overlay) bind(ctx *ui.Context, r ui.Rect) bool {
	if r.W < 10 || r.H < 30 {
		return false
	}
	d.labels = ctx.TextLabels()
	d.Prewarm.drawFrame = ctx.Now()
	if d.Prewarm.SetScale(ctx.RenderScale()) {
		d.metricsScaleChanged = true
		d.checkpoints = checkpoints{}
	}
	return true
}

// advance works in both the build pass and a retained paint callback.
// All placement, cache and batch decisions share this path.
func (d *Overlay) advance(r ui.Rect, comments []Cue, ms int64, start *StartMetrics) {
	resized := d.Width != r.W || d.Height != r.H
	if resized {
		if d.Height != r.H || d.metricsScaleChanged {
			clear(d.Measures)
		}
		d.metricsScaleChanged = false
	}
	var slots []uint32
	restart := resized || len(d.placement.boxes) != len(comments) ||
		d.placement.outside(ms) || ms-d.Last >= ScrollLifetime
	if restart || d.LayoutDirty || ms < d.Last {
		d.Prewarm.Reset()
		d.LayoutDirty = false
		restart = restart || !d.resumeAt(comments, ms, start)
	}
	if restart {
		if d.Height == r.H && len(d.Active) >= 512 {
			slots = d.liveLayouts(ms)
		}
		newInterval := d.placement.outside(ms)
		if resized || len(d.placement.boxes) != len(comments) {
			d.checkpoints = checkpoints{}
		} else if newInterval && !d.metricsScaleChanged {
			d.checkpoints.save(&d.placement, comments, d.Next)
		}
		d.Width, d.Height = r.W, r.H
		d.Next = d.placement.restart(comments, ms, resized)
		if newInterval && d.checkpoints.restore(&d.placement) {
			d.Next = max(d.Next, firstEntrance(comments, ms-ScrollLifetime+1))
		}
		clear(d.Active)
		clear(d.Layouts)
		d.Layouts = d.Layouts[:0]
		d.Active = d.Active[:0]
	}
	// A paused frame doesn't consume the hint. A rewind or a new
	// placement interval discards it along with the old entrance.
	previousBurst := 0
	if d.reserveScrolling && (restart || ms != d.Last) {
		if !restart && ms > d.Last {
			previousBurst = d.scrollingGlyphs(ms, comments[d.Next:])
		}
		d.reserveScrolling = false
	}
	d.Last = ms
	// Most frames expire nothing. Only compact the active slice when a
	// comment actually ends, keeping the draw order of simultaneous cues.
	if len(d.Active) != 0 && ms >= d.nextExpiry {
		d.expire(ms)
	}
	older, moving, spare := len(d.Active), 0, 0
	d.glyphEstimate = d.ReserveBurst(comments[d.Next:], ms)
	// One caption cannot reach the standalone hint threshold.
	multiple := d.Next+1 < len(comments) && comments[d.Next+1].Start <= ms
	adjustment, changed := 0, false
	primeAt := d.Next
	for d.Next < len(comments) && comments[d.Next].Start <= ms {
		if d.Next == primeAt {
			primeAt += d.primeBatch(comments[d.Next:], ms, start)
		}
		c := comments[d.Next]
		if c.End <= d.placement.cut {
			// A shorter fixed caption can expire before an earlier
			// scrolling one. Skip it even inside the surviving run.
			d.Next++
			continue
		}
		m, layout := d.measureWithStart(c, start)
		box := d.placeCue(comments, d.Next, m, start)
		d.Next++
		if c.End > ms && box.Width > 0 && box.Height > 0 {
			if len(d.Active) == 0 || c.End < d.nextExpiry {
				d.nextExpiry = c.End
			}
			d.Active = append(d.Active, Label{
				Box: box, Body: c.Body, FontSize: m.FontSize, Style: c.Style, Index: d.Next - 1,
			})
			if int(c.Row) < len(slots) && slots[c.Row] != 0 && layout == (ui.LabelLayout{}) {
				layout = d.held[slots[c.Row]-1]
			}
			d.Layouts = append(d.Layouts, layout)
			if c.Style.Position == Scroll {
				moving++
				if d.glyphEstimate > 0 && len(c.Body) > burstRunes {
					// Only discount a full two-pass estimate when less
					// than half of it is needed for non-space runes.
					if slots := burstGlyphHint(c.Body); slots < burstRunes && utf8.RuneCountInString(c.Body) >= burstRunes {
						spare += 2*burstRunes - slots
					}
				}
			} else if multiple && len(c.Body) > burstRunes {
				delta := fixedGlyphAdjustment(c.Body, box.Width, d.Width, d.glyphEstimate > 0)
				// Opposite adjustments can cancel. The painter still needs scratch.
				changed = changed || delta != 0
				adjustment += delta
			}
		}
	}
	// A second wave may occupy the space between the visible ends of
	// scrolling art. Keep a full allowance for overlapping rows and
	// shrink only if over half the original hint is still unused. This
	// looks ahead at most one cue per sparse row in this burst.
	spare -= 2 * burstRunes * older
	for i := d.Next; spare > d.glyphEstimate/2 && i < len(comments) && comments[i].Start-ms < ScrollLifetime; i++ {
		spare -= 2 * burstRunes
	}
	if spare > d.glyphEstimate/2 {
		adjustment -= spare
		changed = true
	}
	if adjustment >= fixedGlyphMinimum || d.glyphEstimate > 0 && changed {
		// Leave room for both passes of a typical label, even where
		// clipping removes one pass. Longer labels grow as needed.
		d.glyphEstimate = min(burstGlyphLimit, d.glyphEstimate+adjustment+2*64)
	}
	// A large entrance over an existing group can outgrow the room for
	// either group alone. Scan at most four older labels per new one.
	if moving >= burstBatch && older > 0 && older <= 4*moving {
		d.reserveScrolling = true
	}
	d.glyphEstimate = max(d.glyphEstimate, previousBurst)
	if slots != nil {
		clear(d.held)
		clear(slots)
	}
}

// Inside the same placement interval a short forward seek can use
// normal playback. On a rewind, keep the live prefix only if no
// previously expired cue can reappear.
func (d *Overlay) resumeAt(cues []Cue, ms int64, start *StartMetrics) bool {
	// A supplied batch must still be consumed by the rebuild.
	if d.Next > len(cues) || start != nil && len(start.Entries) != 0 {
		return false
	}
	if ms >= d.Last {
		return true
	}
	// If all Next-len(Active) earlier entrances are guaranteed to be
	// over, the remaining entrances exactly match the active slice.
	first := d.Next - len(d.Active)
	if first > 0 && cues[first-1].Start+ScrollLifetime > ms {
		return false
	}
	if len(d.Active) == 0 || d.Active[len(d.Active)-1].Start <= ms {
		return true
	}
	n := firstEntrance(cues[first:d.Next], ms+1)
	clear(d.Active[n:])
	clear(d.Layouts[n:])
	d.Active = d.Active[:n]
	d.Layouts = d.Layouts[:n]
	d.Next = first + n
	// A later fixed label may have owned the earliest expiry.
	d.nextExpiry = 0
	for i := range d.Active {
		if i == 0 || d.Active[i].End < d.nextExpiry {
			d.nextExpiry = d.Active[i].End
		}
	}
	return true
}

// Shared text cache eviction can otherwise reshape a whole large burst
// on a small seek. Carry only the layouts still alive at ms
// into this rebuild. Placement is independent of these shaped layouts.
func (d *Overlay) liveLayouts(ms int64) []uint32 {
	if ms-d.Last >= ScrollLifetime || d.Last-ms >= ScrollLifetime {
		return nil
	}
	maxRow, live, textBytes := -1, 0, 0
	for i := range d.Active {
		c := &d.Active[i]
		if c.Start <= ms && ms < c.End && d.Layouts[i] != (ui.LabelLayout{}) {
			maxRow = max(maxRow, int(c.Row))
			live++
			textBytes += len(c.Body)
		}
	}
	// Short labels in smaller bursts normally fit the text cache.
	// A thousand long labels can evict one another before a refilter.
	if live == 0 || live < 1024 && textBytes < 64<<10 {
		return nil
	}
	// Row can be near the end of a long movie even for the first
	// survivor. Keep pointers only for the surviving layouts.
	d.heldRows = slices.Grow(d.heldRows[:0], maxRow+1)[:maxRow+1]
	d.held = slices.Grow(d.held[:0], live)
	for i := range d.Active {
		c := &d.Active[i]
		if c.Start <= ms && ms < c.End && d.Layouts[i] != (ui.LabelLayout{}) {
			d.held = append(d.held, d.Layouts[i])
			d.heldRows[c.Row] = uint32(len(d.held))
		}
	}
	return d.heldRows
}

// Bound the expanded hint by the previous maximum for 15,000 rows.
const (
	burstRunes      = 24
	burstBatch      = 64
	burstGlyphLimit = 2 * burstRunes * 15000
	// Below 64 rows, reserve only for a group of long captions larger
	// than a single 240-rune label, including both outline and fill.
	fixedGlyphMinimum = 2 * 256
)

// Return the change to the base hint for a fixed caption. Shrinking
// long captions to fit can reveal more than 24 glyphs. Spacing in
// comment art can leave far fewer visible. Never shrink the estimate
// just because the caption is clipped: other lines might still fit.
func fixedGlyphAdjustment(body string, width, viewport float32, reserved bool) int {
	n, total := 0, 0
	for _, r := range body {
		total++
		if !unicode.IsSpace(r) {
			n++
		}
	}
	if reserved && total >= burstRunes && n <= burstRunes {
		// ReserveBurst counted a full 24 runes, including whitespace.
		return 2 * (n - burstRunes)
	}
	if width > viewport {
		n = min(n, int(float32(n)*viewport/width)+4)
	}
	if n <= burstRunes {
		return 0
	}
	if reserved {
		n -= burstRunes
	}
	return 2 * n
}

// Scrolling labels start outside the clip. On the first moving frame
// after a burst, estimate both passes of the labels still active one
// entrance lead later. Ignore spaces and rows that are about to expire.
func (d *Overlay) scrollingGlyphs(ms int64, pending []Cue) int {
	until := ms + ScrollLeadMS
	glyphs := 0
	for i := range d.Active {
		item := &d.Active[i]
		if item.End > until {
			glyphs += burstGlyphHint(item.Body)
		}
	}
	glyphs = min(glyphs, burstGlyphLimit)
	// Fixed captions recorded alongside the wave enter one lead later.
	// Limit the lookahead to one cue per active label and a quarter of
	// the current estimate. Larger waves get their own entrance hint.
	if n := len(d.Active); len(pending) > n && pending[n].Start <= until {
		return glyphs
	}
	fixed, moving, captions := 0, 0, 0
	for i := range pending {
		c := &pending[i]
		if c.Start > until {
			break
		}
		slots := burstGlyphHint(c.Body)
		if c.Style.Position == Scroll {
			// These rows are still entering the clip. Allow one of two passes.
			moving += slots / 2
		} else {
			captions++
			// Leave another burst or a caption needing its fitted width
			// to the existing entrance estimate.
			if captions >= burstBatch || slots == 2*burstRunes {
				return glyphs
			}
			fixed += slots
		}
		if fixed+moving > glyphs/4 {
			return glyphs
		}
	}
	// Avoid growing for a continuous stream of mostly clipped text.
	if fixed < moving {
		return glyphs
	}
	return min(burstGlyphLimit, glyphs+fixed+moving)
}

// Count both passes of visible text up to the per-row burst estimate.
func burstGlyphHint(body string) int {
	n := 0
	for _, r := range body {
		if !unicode.IsSpace(r) {
			n++
			if n == burstRunes {
				break
			}
		}
	}
	return 2 * n
}

// ReserveBurst avoids repeated growth and copying when a frame admits
// many labels at once. Each rune can contribute both stroke and fill.
// Limit the hint for long, mostly clipped lines. Painting grows normally
// if more glyphs are needed.
func (d *Overlay) ReserveBurst(pending []Cue, ms int64) int {
	if len(pending) < burstBatch || pending[burstBatch-1].Start > ms {
		return 0
	}
	count, glyphs := 0, 0
	for i := range pending {
		c := &pending[i]
		if c.Start > ms {
			break
		}
		if c.End > ms {
			count++
			glyphs += 2 * min(burstRunes, utf8.RuneCountInString(c.Body))
		}
	}
	d.Active = slices.Grow(d.Active, count)
	d.Layouts = slices.Grow(d.Layouts, count)
	return glyphs
}

func (d *Overlay) paint(p *ui.Painter, Bounds ui.Rect) {
	p.Clip(Bounds, 0, func() { d.paintLabels(p, Bounds) })
}

func (d *Overlay) paintLabels(p *ui.Painter, r ui.Rect) {
	labels := d.labels.Painter(p)
	labels.ReserveGlyphs(d.glyphEstimate)
	stroke := strokeWidth(r.H)
	dark, light := ui.NewTextStroke(stroke, ui.RGB(0, 0, 0)), ui.NewTextStroke(stroke, ui.RGB(255, 255, 255))
	font := Font(0)
	for i := range d.Active {
		item := &d.Active[i]
		box := item.Bounds(r, d.Last)
		if box.W == 0 {
			continue
		}
		rgb := item.Style.RGB
		color := ui.RGB(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb))
		border := dark
		if rgb == 0 {
			border = light
		}
		font.Size = item.FontSize
		labels.Draw(&d.Layouts[i], box, item.Body, font, color, border, item.Style.Position != Scroll)
	}
}

// The same text, size and alignment share metrics within a video viewport.
// Cache only numeric geometry for the whole video. Shaped layouts
// live with the active labels above.
func (c Cue) MeasureKey() MeasureKey {
	return MeasureKey{Body: c.Body, Size: c.Style.Size, Fixed: c.Style.Position != Scroll}
}

// Moving text depends only on the height. Fixed text can shrink or align
// multiple lines to the available width. Keep at most one value per key.
func (d *Overlay) CachedMeasure(key MeasureKey) (Metrics, bool) {
	m, ok := d.Measures[key]
	return m, ok && (!key.Fixed || m.FitWidth == d.Width)
}

func (d *Overlay) MeasureCue(c Cue) Metrics {
	m, _ := d.measureWithStart(c, nil)
	return m
}

func (d *Overlay) measureWithStart(c Cue, start *StartMetrics) (Metrics, ui.LabelLayout) {
	var layout ui.LabelLayout
	key := c.MeasureKey()
	if m, ok := d.CachedMeasure(key); ok {
		if _, ok := d.startMeasure(start, c, key); ok {
			delete(start.Entries, key)
		}
		return m, layout
	}
	m, prepared := d.startMeasure(start, c, key)
	if prepared {
		delete(start.Entries, key)
		delete(d.Prewarm.Prepared, key)
	} else if m, prepared = d.Prewarm.Prepared[key]; prepared {
		delete(d.Prewarm.Prepared, key)
	} else {
		layout = d.labels.NewLayout()
		m = Measure(key, d.Width, d.Height, d.FontSize, layout.Extent)
	}
	// The player owns one cue list (at most 15,000 comments).
	if d.Measures == nil {
		d.Measures = make(map[MeasureKey]Metrics)
	}
	d.Measures[key] = m
	return m, layout
}

func (d *Overlay) measureUncached(key MeasureKey) Metrics {
	return Measure(key, d.Width, d.Height, d.FontSize, d.labels.Extent)
}

// Keep each surviving run in paint order. The prefix before the first
// expired label is already in place. Copy the matching layouts with it.
func (d *Overlay) expire(ms int64) {
	write, first := 0, 0
	var next int64
	for i := 0; i <= len(d.Active); i++ {
		if i < len(d.Active) && d.Active[i].End > ms {
			if next == 0 || d.Active[i].End < next {
				next = d.Active[i].End
			}
			continue
		}
		if write < first && first < i {
			copy(d.Active[write:], d.Active[first:i])
			copy(d.Layouts[write:], d.Layouts[first:i])
		}
		write += i - first
		first = i + 1
	}
	clear(d.Active[write:])
	clear(d.Layouts[write:])
	d.Active = d.Active[:write]
	d.Layouts = d.Layouts[:write]
	d.nextExpiry = next
}
