package danmaku

import (
	"cmp"
	"math"
	"slices"
)

type verticalBand struct{ top, bottom float32 }

// Hundreds of fitted labels can each have a different fractional height.
// Keep the first reservations in any lifetime exact. Beyond that, bound
// the number of distinct edges by rounding reservations outwards. This
// never clears occupied pixels or changes the measured box used to paint.
// Use the entrance index (not cache state or the number of previous draws)
// so pre-reserving a fixed caption and replaying it produce the same band.
const exactReservations = 192

func (c plannedComment) reservation(cues []Cue, i int, height float32) verticalBand {
	b := verticalBand{c.Y, c.Y + c.Height}
	if i < exactReservations || c.Start-cues[i-exactReservations].Start >= ScrollLifetime {
		return b
	}
	unit := math.Ceil(float64(height) / exactReservations)
	b.top = float32(math.Floor(float64(b.top)/unit) * unit)
	b.bottom = min(height, float32(math.Ceil(float64(b.bottom)/unit)*unit))
	return b
}

// Count reservations by their vertical boundaries. Adjacent equal-depth
// bands need no internal boundary, even when they belong to different cues.
type coverage []overlapEdge

func (b *coverage) change(y float32, delta int32) {
	k, found := slices.BinarySearchFunc(*b, y, func(e overlapEdge, y float32) int { return cmp.Compare(e.Y, y) })
	if !found {
		*b = slices.Insert(*b, k, overlapEdge{Y: y, delta: delta})
		return
	}
	(*b)[k].delta += delta
	// A fixed run can also carry optional margins from crossing paths.
	if (*b)[k].delta == 0 && (*b)[k].extra == 0 {
		*b = slices.Delete(*b, k, k+1)
	}
}

func (b *coverage) add(c verticalBand, delta int32) {
	// Empty buckets need both endpoints. Add them in order with one growth.
	if len(*b) == 0 && c.top < c.bottom && delta != 0 {
		*b = append(*b, overlapEdge{Y: c.top, delta: delta}, overlapEdge{Y: c.bottom, delta: -delta})
		return
	}
	b.change(c.top, delta)
	b.change(c.bottom, -delta)
}

// Merge sorted boundaries without expanding multiple reservations at
// the same height. Only the hard constraints contribute to overflow cost.
func (p *placement) include(bands coverage, optional bool) {
	if len(bands) == 0 {
		return
	}
	// The first hard group is already sorted and coalesced. Copy it
	// because bottom placement may reflect the result in place.
	if len(p.edges) == 0 && !optional {
		p.edges = append(p.edges, bands...)
		return
	}
	old, out := p.edges, p.scratch[:0]
	for _, e := range bands {
		if optional {
			e.extra, e.delta = e.delta, 0
		}
		for len(old) > 0 && old[0].Y < e.Y {
			out = append(out, old[0])
			old = old[1:]
		}
		if len(old) > 0 && old[0].Y == e.Y {
			e.delta += old[0].delta
			e.extra += old[0].extra
			old = old[1:]
		}
		if e.delta != 0 || e.extra != 0 {
			out = append(out, e)
		}
	}
	p.edges, p.scratch = append(out, old...), p.edges[:0]
}

// Both scrolling labels take D milliseconds to cross W pixels. For a
// separation d in their starts the two endpoint gaps are (W+w)*d/D-w,
// once for each label's width w. Each endpoint clears a margin at the
// first integer millisecond at or after D*(w+margin)/(W+w).
func (b Box) clearance(width, margin float32) int64 {
	w := float64(b.Width)
	ms := float64(ScrollLifetime) * (w + float64(margin)) / (float64(width) + w)
	return min(ScrollLifetime, int64(math.Ceil(ms)))
}

// A previous scrolling label blocks if it has not fully entered yet OR
// if this label would catch it. Move labels from the first set into a
// suffix index once, when their right edge clears the entrance. Query the
// suffix that the new width can catch. The two sets are disjoint.
type scrollIndex struct {
	base     int // all other indices are relative to this entrance
	next     int
	entering coverage
	clearAt  []clearanceBucket
	released []coverage // Fenwick tree in reverse entrance order
}

// Each label clears the entrance once. Link labels that clear on the
// same entrance using their own slots instead of allocating a slice per
// event. Use one-based links so zero is the empty list.
type clearanceBucket struct{ head, next int }

func firstEntrance(cues []Cue, at int64) int {
	k, _ := slices.BinarySearchFunc(cues, at, func(c Cue, t int64) int { return cmp.Compare(c.Start, t) })
	return k
}

// Reserve two edges per row for small coverage sets. Large groups
// often share boundaries, so let their slices grow only as needed.
const coverageHintRows = 8

func (s *scrollIndex) release(k int, b verticalBand) {
	for j := len(s.released) - 1 - k; j < len(s.released); j += j & -j {
		// Bucket j covers j & -j consecutive entrance slots.
		if s.released[j] == nil {
			s.released[j] = make(coverage, 0, 2*min(j&-j, coverageHintRows))
		}
		s.released[j].add(b, 1)
	}
}

// Hold at most two ordinary index windows per direction. Keep only
// compact buckets (up to one doubling of the initial band hint).
const (
	reusableWindow = 4 * placementHistory
	reusableEdges  = 4 * coverageHintRows
)

// Drop the current membership, including all clearance events. These
// slices contain only numbers. No cue or shaped layout survives here.
func (s *scrollIndex) reset() {
	if cap(s.clearAt) > reusableWindow {
		*s = scrollIndex{}
		return
	}
	clear(s.clearAt)
	for i, bands := range s.released {
		if cap(bands) > reusableEdges {
			s.released[i] = nil
		} else {
			s.released[i] = bands[:0]
		}
	}
	*s = scrollIndex{clearAt: s.clearAt[:0], released: s.released[:0]}
}

func (s *scrollIndex) collect(p *placement, cues []Cue, i int, width, height, margin float32, optional bool) {
	c := p.boxes[i]
	// Rebuild from live predecessors on a backward seek or when leaving
	// this window. Cover at least a lifetime ahead, even in a dense burst,
	// so a forward pass never has to replay the same predecessor twice.
	if i < s.base+s.next || i >= s.base+len(s.clearAt) {
		base := firstEntrance(cues, c.Start-ScrollLifetime+1)
		// Reserve space for a typical interval (survivors plus new
		// entrances). Dense intervals also need a full lifetime after
		// the cut, even if the first survivor started well before it.
		end := min(len(cues), i+2*placementHistory)
		until := max(c.Start, p.cut) + ScrollLifetime
		if end < len(cues) && cues[end].Start < until {
			end = firstEntrance(cues, until)
		}
		// Fixed captions never enter this index. A burst at either
		// edge can dwarf the few moving paths that need buckets.
		for base < i && cues[base].Style.Position != Scroll {
			base++
		}
		for end > i+1 && cues[end-1].Style.Position != Scroll {
			end--
		}
		n := end - base
		if cap(s.clearAt) < n || cap(s.clearAt) > reusableWindow {
			*s = scrollIndex{base: base, clearAt: make([]clearanceBucket, n), released: make([]coverage, n+1)}
		} else {
			s.reset()
			s.base = base
			s.clearAt = s.clearAt[:n]
			s.released = s.released[:n+1]
		}
	}
	cues = cues[s.base : s.base+len(s.clearAt)]
	boxes := p.boxes[s.base:]
	i -= s.base
	for s.next < i {
		k := s.next
		b := boxes[k]
		if b.position == Scroll && b.End > c.Start && b.Width > 0 && b.Height > 0 {
			at := b.Start + b.clearance(width, margin)
			if at <= c.Start {
				s.release(k, b.band)
			} else {
				s.entering.add(b.band, 1)
				if j := firstEntrance(cues, at); j < len(cues) {
					s.clearAt[k].next = s.clearAt[j].head
					s.clearAt[j].head = k + 1
				}
			}
		}
		s.next++
		for link := s.clearAt[s.next].head; link != 0; link = s.clearAt[link-1].next {
			j := link - 1
			prev := boxes[j].band
			s.entering.add(prev, -1)
			s.release(j, prev)
		}
	}
	// Always advance both indexes, even during overflow. This keeps a
	// shorter label from having to replay the whole burst. If there is
	// already no gap for the outline, extra horizontal margins cannot
	// open one. Neither the unpadded retry nor overflow uses them.
	if optional && p.firstGap(c.Height, strokeWidth(height)) > height-c.Height {
		return
	}
	// Merge the small suffix buckets before the whole entering set
	// to avoid repeatedly copying that set through the scratch buffer.
	first := firstEntrance(cues, c.Start-c.clearance(width, margin)+1)
	for j := len(cues) - first; j > 0; j -= j & -j {
		p.include(s.released[j], optional)
	}
	p.include(s.entering, optional)
}

// For crossings with fixed captions, keep disjoint power-of-two
// groups of assigned indices of each motion type. A new caption
// only changes the groups it joins. Within a group we may partition by
// width as well as time without changing placement or paint order.
type placementGroups struct {
	rows  []int
	roots []placementGroup
}

type placementGroup struct {
	rows               []int
	child              [2]*placementGroup
	first, last        int
	minWidth, maxWidth float32
	bands              coverage
}

func (s *placementGroups) reset() {
	clear(s.roots)
	s.roots = s.roots[:0]
	s.rows = s.rows[:0]
}

func (s *placementGroups) add(i int, width float32) {
	// Partitioning only permutes indices within each root. Even if an
	// append moves the backing array, the same suffix still contains
	// the union of the merged roots. No ordering within it is required.
	s.rows = append(s.rows, i)
	g := placementGroup{first: i, last: i, minWidth: width, maxWidth: width}
	size := 1
	for n := len(s.roots); n > 0 && len(s.roots[n-1].rows) == size; n-- {
		old := &s.roots[n-1]
		g.first, g.last = min(g.first, old.first), max(g.last, old.last)
		g.minWidth, g.maxWidth = min(g.minWidth, old.minWidth), max(g.maxWidth, old.maxWidth)
		*old = placementGroup{}
		s.roots = s.roots[:n-1]
		size *= 2
	}
	g.rows = s.rows[len(s.rows)-size:]
	s.roots = append(s.roots, g)
}

func (s *placementGroups) collect(p *placement, c plannedComment, end int, width, margin float32) {
	// Combine counts from the smallest root first. The order of
	// reservations and the order of painting are independent of this.
	for i := len(s.roots) - 1; i >= 0; i-- {
		s.roots[i].collect(p, c, end, width, margin)
	}
}

// Short-lived group summaries and initial edge buffers live until the
// next placement cut. Allocate in small blocks so a growing tree never
// moves previously issued nodes. Retain at most 256 nodes and 2048 edges.
const (
	groupBlock     = 16
	edgeBlock      = groupBlock * coverageHintRows
	maxGroupBlocks = 16
)

type groupScratch struct {
	nodes   []*[groupBlock]placementGroup
	edges   []*[edgeBlock]overlapEdge
	n, used int
}

func (g *groupScratch) next() *placementGroup {
	i := g.n / groupBlock
	if i == maxGroupBlocks {
		return new(placementGroup)
	}
	if i == len(g.nodes) {
		g.nodes = append(g.nodes, new([groupBlock]placementGroup))
	}
	node := &g.nodes[i][g.n%groupBlock]
	g.n++
	return node
}

func (g *groupScratch) reserve(n int) coverage {
	i, offset := g.used/edgeBlock, g.used%edgeBlock
	if offset+n > edgeBlock {
		i++
		offset = 0
	}
	if i >= maxGroupBlocks || n > edgeBlock {
		return make(coverage, 0, n)
	}
	if i == len(g.edges) {
		g.edges = append(g.edges, new([edgeBlock]overlapEdge))
	}
	g.used = i*edgeBlock + offset + n
	// A growing band must not overwrite its neighbor.
	return g.edges[i][offset : offset : offset+n]
}

func (g *groupScratch) reset() {
	// Forget rows, descendants and grown bands. The edge blocks hold
	// only numbers, and are issued as empty slices again.
	for i := 0; i < g.n; i += groupBlock {
		clear(g.nodes[i/groupBlock][:])
	}
	g.n, g.used = 0, 0
}

func (p *placement) summarizeGroup(rows []int) *placementGroup {
	boxes := p.boxes
	g := p.groups.next()
	*g = placementGroup{rows: rows, first: rows[0], last: rows[0], minWidth: boxes[rows[0]].Width}
	for _, i := range rows {
		b := boxes[i].Box
		g.first, g.last = min(g.first, i), max(g.last, i)
		g.minWidth, g.maxWidth = min(g.minWidth, b.Width), max(g.maxWidth, b.Width)
	}
	return g
}

// Many groups are merged or rejected by their time and width bounds
// without ever contributing to a conflict. The assigned boxes are
// immutable for the lifetime of this group, so defer the vertical index.
func (f *placementGroup) include(p *placement, optional bool) {
	if f.bands == nil {
		f.bands = p.groups.reserve(2 * min(len(f.rows), coverageHintRows))
		for _, i := range f.rows {
			f.bands.add(p.boxes[i].band, 1)
		}
	}
	p.include(f.bands, optional)
}

func (f *placementGroup) collect(p *placement, c plannedComment, end int, width, margin float32) {
	if f.first >= end || p.boxes[f.last].End <= c.Start {
		return
	}
	a, b := p.boxes[f.first], p.boxes[f.last]
	if f.first == f.last {
		if gap := c.horizontalGap(a, width); gap < margin {
			f.include(p, gap >= LabelWidthAllowance)
		}
		return
	}
	if f.last < end && a.End > c.Start {
		if c.position != Scroll && a.position != Scroll {
			f.include(p, false)
			return
		}
		// For either crossing direction, delaying the other label
		// decreases the first signed gap and increases the second.
		// The widest label bounds both gaps from below, the narrowest
		// bounds them from above. Descend only if the bounds disagree.
		a.Width, b.Width = f.maxWidth, f.maxWidth
		_, firstGap := c.sideGaps(a, width)
		lastGap, _ := c.sideGaps(b, width)
		best := max(firstGap, lastGap)
		if best >= margin {
			return
		}
		a.Width, b.Width = f.minWidth, f.minWidth
		worst := max(c.horizontalGap(a, width), c.horizontalGap(b, width))
		if worst < LabelWidthAllowance || best >= LabelWidthAllowance && worst < margin {
			f.include(p, best >= LabelWidthAllowance)
			return
		}
	}
	// Only ambiguous groups need children. Split on the larger
	// horizontal spread. Compare the distance travelled between the
	// first and last entries with half the difference in fixed widths.
	// Split by time at lifetime boundaries.
	if f.child[0] == nil {
		movingWidth := c.Width
		if a.position == Scroll {
			movingWidth = f.maxWidth
		}
		dx := float32(b.Start-a.Start) * (width + movingWidth) / float32(ScrollLifetime)
		if f.last < end && a.End > c.Start && dx < (f.maxWidth-f.minWidth)/2 {
			slices.SortFunc(f.rows, func(i, j int) int {
				if order := cmp.Compare(p.boxes[i].Width, p.boxes[j].Width); order != 0 {
					return order
				}
				return cmp.Compare(i, j)
			})
		} else {
			slices.Sort(f.rows)
		}
		mid := len(f.rows) / 2
		f.child[0] = p.summarizeGroup(f.rows[:mid])
		f.child[1] = p.summarizeGroup(f.rows[mid:])
	}
	for _, child := range f.child {
		child.collect(p, c, end, width, margin)
	}
}
