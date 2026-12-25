package danmaku

import "slices"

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

// A slot belongs to an index in the current, filtered entrance order.
// A fixed caption may be positioned ahead of its turn to paint.
type plannedComment struct {
	Box
	band     verticalBand
	position Position
	visited  bool
}

type placement struct {
	burst            bool
	noFit            [2]float32 // smallest height that did not fit from each edge
	occupied         coverage
	boxes            []plannedComment
	fixedOrder       []int // at most fixedPriority+1 upcoming fixed rows
	fixedFrom        int   // moving entrance that last requested the window
	fixedScanned     int   // next entrance to examine
	cuts             []int64
	cut, nextCut     int64
	moving           [2]scrollIndex // actual width, then preferred horizontal margin
	fixed, scrolling placementGroups
	groups           groupScratch
	// Scratch for one placement. No glyphs or source text are retained.
	edges, scratch []overlapEdge
	// Conflicts before bottom reflection for adjacent fixed captions:
	// earlier fixed labels alone, then with crossing paths included.
	fixedRun, withPaths coverage
	fixedNext           int // eligible successor, or zero
}

// In an opening burst all moving labels enter together and cover the
// center at the same instant. If all fixed captions cover that instant
// too, every pair conflicts. One coverage map then suffices, including
// the priority reservations, without building time or width indexes.
func commonCenter(cues []Cue) bool {
	if len(cues) == 0 {
		return false
	}
	var middle int64
	moving := false
	for _, c := range cues {
		if c.Style.Position == Scroll {
			at := c.Start + ScrollLifetime/2
			if moving && at != middle {
				return false
			}
			moving, middle = true, at
		}
	}
	if !moving {
		middle = cues[len(cues)-1].Start
	}
	for _, c := range cues {
		if middle < c.Start || middle >= c.End {
			return false
		}
	}
	return true
}

// A long chain of displacements could require shaping the entire video
// on a first seek. Break it at the same media times for playback and
// seeking. Count expirations, not entrances: fixed and moving labels can
// exit in a different order.
const placementHistory = 192

// Fixed priority is a placement rule, independent of the prewarm quota.
const fixedPriority = 4

func placementCuts(cues []Cue) []int64 {
	if len(cues) <= placementHistory {
		return nil
	}
	// Cues are ordered by Start. All moving labels have one lifetime
	// and both fixed positions share another. Merge their ordered ends
	// directly, counting simultaneous expirations as a single event.
	next := func(i int, moving bool) int {
		for i < len(cues) && (cues[i].Style.Position == Scroll) != moving {
			i++
		}
		return i
	}
	var cuts []int64
	scroll, fixed := next(0, true), next(0, false)
	started, ended, base := 0, 0, 0
	for ended < len(cues) {
		var at int64
		if fixed == len(cues) || scroll < len(cues) && cues[scroll].End < cues[fixed].End {
			at = cues[scroll].End
		} else {
			at = cues[fixed].End
		}
		for scroll < len(cues) && cues[scroll].End == at {
			ended++
			scroll = next(scroll+1, true)
		}
		for fixed < len(cues) && cues[fixed].End == at {
			ended++
			fixed = next(fixed+1, false)
		}
		if ended == len(cues) {
			break
		}
		for started < len(cues) && cues[started].Start < at {
			started++
		}
		live := started - ended
		// restart already stops at a gap of a full scrolling lifetime.
		if live == 0 && cues[started].Start-cues[started-1].Start >= ScrollLifetime {
			base = ended
			continue
		}
		// Keep less than one history budget of expired work, or less
		// than the work of displaying the current burst. Rebuilding
		// survivors then costs at most one placement per expiration.
		if ended-base >= max(placementHistory, live) {
			cuts = append(cuts, at)
			base = ended
		}
	}
	return cuts
}

func (p *placement) refilter() {
	// The numeric slots contain no text or layouts. Reuse their storage
	// but force restart to clear and reindex even a same-length filter.
	p.resetMoving()
	*p = placement{boxes: p.boxes[:0], moving: p.moving}
}

func (p *placement) resetMoving() {
	for i := range p.moving {
		p.moving[i].reset()
	}
}

func (p *placement) outside(ms int64) bool {
	return ms < p.cut || p.nextCut != 0 && ms >= p.nextCut
}

// Reuse positions inside one interval. At its boundary, lay out all
// surviving labels in entrance order, retaining their original clocks.
func (p *placement) restart(cues []Cue, ms int64, resized bool) int {
	if len(p.boxes) != len(cues) {
		p.burst = commonCenter(cues)
		p.cuts = placementCuts(cues)
		resized = true
	}
	if resized || p.outside(ms) {
		n, _ := slices.BinarySearch(p.cuts, ms+1)
		p.cut, p.nextCut = 0, 0
		if n > 0 {
			p.cut = p.cuts[n-1]
		}
		if n < len(p.cuts) {
			p.nextCut = p.cuts[n]
		}
		p.boxes = slices.Grow(p.boxes[:0], len(cues))[:len(cues)]
		clear(p.boxes)
		p.occupied = p.occupied[:0]
		p.noFit = [2]float32{}
		p.fixedNext = 0
		p.resetMoving()
		p.groups.reset()
		p.fixed.reset()
		p.scrolling.reset()
		p.fixedOrder = p.fixedOrder[:0]
		p.fixedFrom, p.fixedScanned = 0, 0
	}
	first := firstEntrance(cues, ms-ScrollLifetime+1)
	for first < len(cues) && cues[first].End <= ms {
		first++
	}
	if first < len(cues) && cues[first].Start <= ms {
		for first > 0 && !p.boxes[first-1].visited && cues[first-1].Start+ScrollLifetime > max(cues[first].Start, p.cut) {
			first--
		}
	}
	return first
}

// Only the next four fixed captions can have priority. A fifth
// signals that a later caption may need to avoid this moving label.
// Reuse the window as entrances advance and rescan it on a seek back.
func (p *placement) fixedPath(cues []Cue, i int) []int {
	if i < p.fixedFrom {
		p.fixedOrder = p.fixedOrder[:0]
		p.fixedScanned = 0
	}
	p.fixedFrom = i
	for len(p.fixedOrder) > 0 && p.fixedOrder[0] < i {
		p.fixedOrder = slices.Delete(p.fixedOrder, 0, 1)
	}
	p.fixedScanned = max(i+1, p.fixedScanned)
	for len(p.fixedOrder) <= fixedPriority && p.fixedScanned < len(cues) &&
		cues[p.fixedScanned].Start < cues[i].End {
		j := p.fixedScanned
		p.fixedScanned++
		if cues[j].Style.Position != Scroll && cues[j].End > p.cut {
			p.fixedOrder = append(p.fixedOrder, j)
		}
	}
	return p.fixedOrder[:min(fixedPriority, len(p.fixedOrder))]
}

// admit handles the priority order, including cache hits. The caller
// supplies numeric dimensions only for unplaced fixed captions.
func (p *placement) admit(cues []Cue, i int, m Metrics, width, height float32, measure func(Cue) Metrics) Box {
	p.boxes[i].visited = true
	if p.boxes[i].End != 0 {
		return p.boxes[i].Box
	}
	// Grant priority to the next four fixed captions along this path.
	// All entrances processed in a frame refer to at most the same four
	// still-future slots. Count slots even on cache hits so a cold seek
	// and warm playback make exactly the same decisions.
	end := i
	if cues[i].Style.Position == Scroll {
		for _, j := range p.fixedPath(cues, i) {
			if cues[j].Start >= cues[i].End {
				break
			}
			if p.boxes[j].End == 0 {
				p.place(cues, j, i, measure(cues[j]), width, height)
			}
			end = j + 1
		}
	}
	return p.place(cues, i, end, m, width, height)
}

func (p *placement) place(cues []Cue, i, end int, m Metrics, width, height float32) Box {
	cue := cues[i]
	c := &p.boxes[i]
	c.Box = Box{Row: cue.Row, Start: cue.Start, End: cue.End, Width: m.Width, Height: m.Height}
	c.position = cue.Style.Position
	next := p.fixedNext
	p.fixedNext = 0
	if c.Width <= 0 || c.Height <= 0 {
		return c.Box
	}
	if c.Height < height {
		p.edges = p.edges[:0]
		if p.burst {
			p.edges = append(p.edges, p.occupied...)
		} else {
			p.collectConflicts(cues, i, end, next, width, height)
		}
		if c.position == Bottom {
			// Search from the bottom using the same preferred-edge rule.
			for j := range p.edges {
				e := &p.edges[j]
				e.Y, e.delta, e.extra = height-e.Y, -e.delta, -e.extra
			}
			slices.Reverse(p.edges)
			c.Y = height - c.Height - p.chooseY(c.Height, height, c.position)
		} else {
			c.Y = p.chooseY(c.Height, height, c.position)
		}
	}
	c.band = c.reservation(cues, i, height)
	if p.burst {
		p.occupied.add(c.band, 1)
	} else if c.position != Scroll {
		p.fixed.add(i, c.Width)
	} else if len(p.fixedOrder) > fixedPriority {
		// Only a fixed caption beyond the priority slots can still need
		// this moving label in its conflict index.
		p.scrolling.add(i, c.Width)
	}
	return c.Box
}

func (p *placement) collectConflicts(cues []Cue, i, end, next int, width, height float32) {
	c := &p.boxes[i]
	margin := max(4, height/30)
	if c.position == Scroll {
		// Merge fixed groups before the usually larger moving sets.
		p.fixed.collect(p, *c, end, width, margin)
		p.moving[0].collect(p, cues, i, width, height, LabelWidthAllowance, false)
		p.moving[1].collect(p, cues, i, width, height, margin, true)
		return
	}

	// Consecutive fixed captions with identical timing block each
	// other at every width. Only reuse normal entrances: priority
	// reservations have a different cutoff for moving predecessors.
	reuse := end == i && i > 0 && i == next
	sameWidth := reuse && p.boxes[i-1].Width == c.Width
	more := end == i && i+1 < len(cues) && cues[i+1].Style.Position != Scroll &&
		cues[i+1].Start == c.Start && cues[i+1].End == c.End
	if more {
		// A different crossing can uncover a gap that did not fit.
		if !reuse || len(p.scrolling.roots) > 0 && !sameWidth {
			p.noFit = [2]float32{}
		}
		p.fixedNext = i + 1
	}
	if reuse {
		p.fixedRun.add(p.boxes[i-1].band, 1)
	} else {
		p.fixed.collect(p, *c, i, width, margin)
		if more {
			p.fixedRun = append(p.fixedRun[:0], p.edges...)
		}
	}

	// Equal widths also meet exactly the same scrolling labels.
	if sameWidth && len(p.scrolling.roots) > 0 {
		p.withPaths.add(p.boxes[i-1].band, 1)
		p.edges = append(p.edges, p.withPaths...)
		return
	}
	if reuse {
		p.edges = append(p.edges, p.fixedRun...)
	}
	p.scrolling.collect(p, *c, end, width, margin)
	if more && len(p.scrolling.roots) > 0 {
		p.withPaths = append(p.withPaths[:0], p.edges...)
	}
}

// The signed gap of two linearly moving intervals over their shared
// lifetime. A nonnegative gap requires the same interval to stay to the
// left at both ends. This catches passes even between two clear endpoints.
func (c plannedComment) horizontalGap(b plannedComment, width float32) float32 {
	left, right := c.sideGaps(b, width)
	return max(left, right)
}

func (c plannedComment) sideGaps(b plannedComment, width float32) (float32, float32) {
	delta := func(at int64) float32 {
		return c.left(at, width, c.position) - b.left(at, width, b.position)
	}
	a, z := delta(max(c.Start, b.Start)), delta(min(c.End, b.End))
	return min(a, z) - b.Width, -max(a, z) - c.Width
}

// Between two consecutive edges the number of overlapping labels is
// constant. Optional edges only enforce the preferred horizontal gap.
// Even counting both constraints, at most 2 * 65536 contributions
// can coincide because every cue has a unique uint16 source row.
type overlapEdge struct {
	Y            float32
	delta, extra int32
}

func strokeWidth(height float32) float32 { return 2 * max(1, height/280) }

// firstGap returns the first candidate top edge, which can be past
// the last usable position. Only the padded search counts extra bands.
func (p *placement) firstGap(h, gap float32) float32 {
	y, depth := float32(0), int32(0)
	for _, e := range p.edges {
		if gap == 0 && e.delta == 0 {
			continue
		}
		if depth == 0 && y+h+gap <= e.Y {
			break
		}
		depth += e.delta
		if gap != 0 {
			depth += e.extra
		}
		if depth == 0 {
			y = max(y, e.Y+gap)
		}
	}
	return y
}

// Keep room for the outline if possible, then retry without margins.
func (p *placement) chooseY(h, height float32, pos Position) float32 {
	limit := height - h
	// Within a common-center burst or a fixed run with unchanged
	// crossings, coverage only grows. After both searches fail, a
	// label at least as tall can go straight to overflow. Reflection
	// can round the gap, so remember the two directions separately.
	monotonic := p.burst || p.fixedNext != 0
	side := 0
	if pos == Bottom {
		side = 1
	}
	if monotonic && p.noFit[side] > 0 && h >= p.noFit[side] {
		return p.leastOverlap(h, limit)
	}
	for _, gap := range [...]float32{strokeWidth(height), 0} {
		if y := p.firstGap(h, gap); y <= limit {
			return y
		}
	}
	if monotonic {
		p.noFit[side] = h
	}
	return p.leastOverlap(h, limit)
}

// Minimize the sum of intersecting heights, including prior overflows.
// The slope of that sum is the coverage at y+h minus the coverage at y.
// Sweep those two sets of events together, keeping the first minimum.
func (p *placement) leastOverlap(h, limit float32) float32 {
	var prev, best float32
	var slope int32
	var cost, lowest float64 // relative to cost at zero
	edges := p.edges
	// Events at or before zero only set the initial slope. This
	// includes slightly negative edges after bottom reflection.
	top, bottom := 0, 0
	for bottom < len(edges) && edges[bottom].Y <= h {
		slope += edges[bottom].delta
		bottom++
	}
	for top < len(edges) && edges[top].Y <= 0 {
		slope -= edges[top].delta
		top++
	}
	for top < len(edges) {
		y, change := edges[top].Y, -edges[top].delta
		if bottom < len(edges) && edges[bottom].Y-h <= y {
			y, change = edges[bottom].Y-h, edges[bottom].delta
			bottom++
		} else {
			top++
		}
		if change == 0 {
			continue
		}
		if y >= limit {
			// No later event can affect the visible interval.
			cost += float64(slope) * (float64(limit) - float64(prev))
			if cost < lowest {
				return limit
			}
			break
		}
		cost += float64(slope) * (float64(y) - float64(prev))
		if cost < lowest {
			best, lowest = y, cost
		}
		slope += change
		prev = y
	}
	return best
}
