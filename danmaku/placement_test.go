package danmaku

import (
	"cmp"
	"slices"
	"strconv"
	"testing"
)

// Inject fractional text metrics independently of installed fonts.
func placeMeasured(width, height float32, items ...plannedComment) []plannedComment {
	d, cues := measuredOverlay(width, height, items)
	for i, cue := range cues {
		d.placeCue(cues, i, d.MeasureCue(cue), nil)
	}
	return d.placement.boxes
}

func measuredOverlay(width, height float32, items []plannedComment) (Overlay, []Cue) {
	cues := make([]Cue, len(items))
	d := Overlay{Width: width, Height: height, Measures: make(map[MeasureKey]Metrics)}
	for i, item := range items {
		cues[i] = Cue{Body: strconv.Itoa(i), Row: uint16(i), Start: item.Start, End: item.End,
			Style: Style{Position: item.position}}
		d.Measures[cues[i].MeasureKey()] = Metrics{Width: item.Width, Height: item.Height, FitWidth: width}
	}
	d.placement.restart(cues, 0, true)
	return d, cues
}

func (p *placement) addBand(top, bottom float32, crosses bool) {
	p.include(coverage{{Y: top, delta: 1}, {Y: bottom, delta: -1}}, !crosses)
}

func TestDanmakuScrollAvoidsOvertake(t *testing.T) {
	a := Box{Start: 0, End: ScrollLifetime, Width: 64, Height: 26.125}
	b := Box{Start: 800, End: 800 + ScrollLifetime, Width: 350, Height: 26}
	c := Box{Start: 1800, End: 1800 + ScrollLifetime, Width: 50, Height: 26}
	if b.X(b.Start, 640) <= a.X(b.Start, 640)+a.Width || b.X(a.End, 640) >= 0 {
		t.Fatal("test setup: expected a clear entrance followed by a pass")
	}
	boxes := placeMeasured(640, 360, plannedComment{Box: a}, plannedComment{Box: b}, plannedComment{Box: c})
	if boxes[0].Y != 0 || boxes[1].Y != a.Height+2*float32(360)/280 || boxes[2].Y != 0 {
		t.Fatalf("expected exact measured offset for catch-up and reuse for safe motion: %+v", boxes)
	}
	if a.X(a.Start, 640) != 640 || a.X(a.End, 640) != -a.Width {
		t.Fatal("wrong timeline endpoints")
	}
}

func TestDanmakuFixedStackAndSaturation(t *testing.T) {
	top := plannedComment{position: Top, Box: Box{End: FixedLifetime, Width: 85, Height: 30}}
	bottom := top
	bottom.position = Bottom
	items := []plannedComment{top, bottom, top, bottom}
	bottom.Start, bottom.End = FixedLifetime, 2*FixedLifetime
	for range 100 {
		items = append(items, bottom)
	}
	boxes := placeMeasured(640, 360, items...)
	if boxes[0].Y != 0 || boxes[1].Y != 330 || boxes[2].Y < 30 || boxes[3].Y > 300 || boxes[4].Y != 330 {
		t.Fatalf("fixed anchors, stacking or expiry changed: %+v", boxes[:5])
	}
	for _, b := range boxes {
		if b.Y < 0 || b.Y+b.Height > 360 {
			t.Fatalf("overflow clipped: %+v", b)
		}
	}
}

func TestDanmakuFixedDuringCrossing(t *testing.T) {
	move := plannedComment{Box: Box{End: ScrollLifetime, Width: 80, Height: 35}}
	top := plannedComment{position: Top, Box: Box{Start: 500, End: 3500, Width: 100, Height: 40}}
	// The moving label passes entirely through the fixed one. Both endpoints
	// are clear, but the boxes would coincide at 2 s if placed at the same Y.
	boxes := placeMeasured(640, 360, move, top)
	if boxes[0].Y < top.Height || boxes[1].Y != 0 {
		t.Fatalf("a later fixed label should have the top and a clear path: %+v", boxes)
	}
	top.Start, top.End = 3300, 6300
	boxes = placeMeasured(640, 360, move, top)
	if boxes[0].Y != 0 || boxes[1].Y != 0 {
		t.Fatalf("disjoint paths did not share a band: %+v", boxes)
	}
}

// Exhaust all patterns of holes in a short viewport. For integer heights,
// all slope changes occur at integer coordinates. Score every pixel as
// an independent reference for both the free fit and the overflow rule.
func TestDanmakuFreeBandAndLeastOverlap(t *testing.T) {
	const height = 8
	var p placement
	for mask := 0; mask < 1<<height; mask++ {
		p.edges = p.edges[:0]
		for k := height - 1; k >= 0; k-- {
			if mask&(1<<k) != 0 {
				p.addBand(float32(k), float32(k+1), true)
			}
		}
		for h := 1; h <= height; h++ {
			want, least := 0, height+1
			for y := 0; y+h <= height; y++ {
				overlap, margin := 0, true
				for k := range height {
					if mask&(1<<k) == 0 {
						continue
					}
					if k >= y && k < y+h {
						overlap++
					}
					if k >= y-2 && k < y+h+2 {
						margin = false
					}
				}
				if margin {
					want = y
					break
				}
				if overlap < least {
					want, least = y, overlap
				}
			}
			if got := p.chooseY(float32(h), height, Scroll); got != float32(want) {
				t.Fatalf("mask %08b height %d: got y=%g, want %d", mask, h, got, want)
			}
		}
	}
	// Account for every caption in a crowded band, including overflows.
	p.edges = p.edges[:0]
	p.addBand(0, 5, true)
	p.addBand(0, 5, true)
	p.addBand(5, 8, true)
	if y := p.chooseY(4, height, Scroll); y != 4 {
		t.Fatalf("overlapping the crowded edge, got y=%g", y)
	}
	p.edges = p.edges[:0]
	p.addBand(0, 4, false)
	p.addBand(4, 8, true)
	if y := p.chooseY(4, height, Scroll); y != 0 {
		t.Fatalf("did not give up a margin to prevent an actual collision, got y=%g", y)
	}
}

func TestDanmakuHorizontalGap(t *testing.T) {
	const at = 86_399_000
	for _, width := range []float32{640, 853.375, 1920, 3840} {
		for _, w := range []float32{0.25, 52, 317.625, 640, 1920, 24448.5} {
			prev := plannedComment{Box: Box{Start: at, End: at + ScrollLifetime, Width: w}}
			for _, offset := range []int64{0, 800, 1999, 3000, 3999} {
				moving := plannedComment{Box: Box{Start: at + offset, End: at + offset + ScrollLifetime, Width: 350}}
				crosses := false
				for ms := moving.Start; ms < prev.End; ms++ {
					x, y := moving.X(ms, width), prev.X(ms, width)
					if x < y+w && y < x+moving.Width {
						crosses = true
						break
					}
				}
				indexed := offset < max(prev.clearance(width, 0), moving.clearance(width, 0))
				if indexed != crosses || (moving.horizontalGap(prev, width) < 0) != crosses {
					t.Fatalf("viewport %g, text %g, offset %d: sampled crossing %t", width, w, offset, crosses)
				}
			}
		}
	}
}

// Same start does not imply identical widths. Later labels can pass
// through part of a burst while clearing the rest of it.
func TestDanmakuBurstIndividualPositions(t *testing.T) {
	var items []plannedComment
	for _, at := range []int64{-1000, 0, 91, 950, 2300, 3200, 4500} {
		for i := range 31 {
			pos, lifetime := Scroll, ScrollLifetime
			if i < 5 && at >= 0 {
				pos, lifetime = Top, FixedLifetime
				if i%2 == 1 {
					pos = Bottom
				}
			}
			items = append(items, plannedComment{position: pos, Box: Box{
				Start: at, End: at + lifetime, Width: float32(1+i*157%9600) / 8, Height: float32(53+i*17%297) / 4,
			}})
		}
	}
	for _, height := range []float32{180, 360, 480.125} {
		got := placeMeasured(853.375, height, items...)
		want := individualPositions(853.375, height, items)
		for i, b := range got {
			if b.Box != want[i].Box {
				t.Fatalf("height %g row %d: burst %+v, individual %+v", height, i, b.Box, want[i].Box)
			}
		}
	}
}

// Independently sort by placement priority, then inspect every previous
// caption. A moving label yields to the next four fixed labels. The
// entrance and paint order is unchanged.
func individualPositions(width, height float32, items []plannedComment) []plannedComment {
	boxes := slices.Clone(items)
	order, priority := make([]int, len(items)), make([]int, len(items))
	fixed := 0
	for i := range boxes {
		boxes[i].Row = uint16(i)
		order[i] = i
		if boxes[i].position == Scroll {
			priority[i] = 2*(fixed+4) + 1
		} else {
			fixed++
			priority[i] = 2 * fixed
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(priority[i], priority[j]) })
	var p placement
	for n, i := range order {
		c := boxes[i]
		if c.Height >= height {
			continue
		}
		p.edges = p.edges[:0]
		for _, j := range order[:n] {
			b := boxes[j]
			if b.End <= c.Start || b.Start >= c.End {
				continue
			}
			if gap := c.horizontalGap(b, width); gap < max(4, height/30) {
				top, bottom := b.Y, b.Y+b.Height
				if c.position == Bottom {
					top, bottom = height-bottom, height-top
				}
				p.addBand(top, bottom, gap < LabelWidthAllowance)
			}
		}
		y := p.chooseY(c.Height, height, c.position)
		if c.position == Bottom {
			y = height - c.Height - y
		}
		boxes[i].Y = y
	}
	return boxes
}

func TestDanmakuLaterFixedAvoidsMoving(t *testing.T) {
	move := plannedComment{Box: Box{End: ScrollLifetime, Width: 80, Height: 35}}
	fixed := plannedComment{position: Bottom, Box: Box{Start: 1000, End: 4000, Width: 90, Height: 30}}
	top := fixed
	top.position = Top
	boxes := placeMeasured(640, 360, move, fixed, fixed, fixed, fixed, top)
	if len(boxes) != 6 || boxes[0].Y != 0 || boxes[5].Y < move.Height || boxes[5].Y >= 100 {
		t.Fatalf("fifth fixed caption did not avoid the earlier crossing: %+v", boxes)
	}
}

func TestScrollMarginAfterOverflow(t *testing.T) {
	// At 261 ms only the last predecessor is within the preferred
	// horizontal margin. No label still blocks the unpadded path.
	var items []plannedComment
	for _, at := range []int64{0, 1, 2, 3, 261} {
		items = append(items, plannedComment{Box: Box{
			Start: at, End: at + ScrollLifetime, Width: 40, Height: 40,
		}})
	}
	d, cues := measuredOverlay(640, 100, items)
	want := individualPositions(640, 100, items)
	for i, c := range cues {
		got := d.placeCue(cues, i, d.MeasureCue(c), nil)
		if got != want[i].Box {
			t.Fatalf("row %d: indexed %+v, individual %+v", i, got, want[i].Box)
		}
		if i == 2 || i == 3 {
			if next := d.placement.moving[1].next; next != i {
				t.Fatalf("row %d: margin index stopped at %d", i, next)
			}
			for _, e := range d.placement.edges {
				if e.extra != 0 {
					t.Fatalf("row %d: merged optional bands during overflow", i)
				}
			}
		}
		if i == 4 && got.Y != 44 {
			t.Fatalf("lost the preferred margin after overflow: y=%g", got.Y)
		}
	}
}

func TestScrollIndexBetweenFixedGroups(t *testing.T) {
	const group = 64
	items := make([]plannedComment, 2*group+2)
	for i := range items {
		pos, at, life := Top, int64(100), FixedLifetime
		if i == group || i == group+1 {
			pos, at, life = Scroll, int64(300+i-group), ScrollLifetime
		} else if i > group+1 {
			pos, at = Bottom, 1000
		}
		items[i] = plannedComment{position: pos, Box: Box{Start: at, End: at + life, Width: 76, Height: 24}}
	}
	want := individualPositions(640, 360, items)
	d, cues := measuredOverlay(640, 360, items)
	for i, c := range cues {
		if got := d.placeCue(cues, i, d.MeasureCue(c), nil); got != want[i].Box {
			t.Fatalf("row %d: indexed %+v, individual %+v", i, got, want[i].Box)
		}
	}
	for _, index := range d.placement.moving {
		if index.base != group || len(index.clearAt) != 2 {
			t.Fatalf("moving index includes fixed rows: base %d, length %d", index.base, len(index.clearAt))
		}
	}
}

func TestDanmakuIndexAfterSeek(t *testing.T) {
	var items []plannedComment
	for i := range 480 {
		at := int64((i/160)*13000 + (i%160)*30)
		pos, life := Scroll, ScrollLifetime
		if i%5 == 1 {
			pos, life = Top, FixedLifetime
		}
		if i%7 == 3 {
			pos, life = Bottom, FixedLifetime
		}
		items = append(items, plannedComment{position: pos, Box: Box{
			Row: uint16(i), Start: at, End: at + life, Width: float32(303+i*791%9100) / 8, Height: float32(122+i*37%230) / 8,
		}})
	}
	const width, height = 640, 360
	want := individualPositions(width, height, items)
	d, cues := measuredOverlay(width, height, items)
	for _, ms := range []int64{28700, 2100, 3300, 14300, 8000, 19000, 34000, 1000, 30270} {
		first := d.placement.restart(cues, ms, false)
		for i := first; i < len(cues) && cues[i].Start <= ms; i++ {
			got := d.placeCue(cues, i, d.MeasureCue(cues[i]), nil)
			if got != want[i].Box {
				t.Fatalf("at %d ms row %d: indexed %+v, individual %+v", ms, i, got, want[i].Box)
			}
		}
	}
}

// The index must discard distant rows without losing earlier live
// labels when it advances or reconstructs an unvisited region.
func TestScrollIndexWindow(t *testing.T) {
	items := make([]plannedComment, 4*placementHistory)
	for i := range items {
		at := int64(i * 40)
		items[i] = plannedComment{Box: Box{
			Start: at, End: at + ScrollLifetime,
			Width: float32(16 + i*89%1300), Height: float32(12 + i*13%50),
		}}
		if i%7 == 0 {
			items[i].position = Bottom
			items[i].End = at + FixedLifetime
		}
	}
	want := individualPositions(640, 360, items)
	d, cues := measuredOverlay(640, 360, items)
	for i, cue := range cues {
		got := d.placeCue(cues, i, d.MeasureCue(cue), nil)
		if got != want[i].Box {
			t.Fatalf("row %d: indexed %+v, individual %+v", i, got, want[i].Box)
		}
		for j, s := range d.placement.moving {
			const limit = 2*placementHistory + 100
			if len(s.clearAt) > limit || len(s.released) > limit+1 {
				t.Fatalf("row %d, index %d: %d clearance and %d coverage buckets for at most 100 simultaneous rows", i, j, len(s.clearAt), len(s.released))
			}
		}
	}
}

func TestScrollIndexRefilter(t *testing.T) {
	var d Overlay
	s := &d.placement.moving[0]
	s.base, s.next = 9, 3
	s.entering.add(verticalBand{1, 4}, 1)
	s.clearAt = make([]clearanceBucket, 4)
	s.clearAt[3] = clearanceBucket{head: 3, next: 1}
	s.released = make([]coverage, 5)
	s.released[1].add(verticalBand{3, 6}, 1)
	s.released[4] = make(coverage, 1, reusableEdges+1)
	events, small := &s.clearAt[0], &s.released[1][0]
	large := &d.placement.moving[1]
	large.clearAt = make([]clearanceBucket, reusableWindow+1)
	large.released = make([]coverage, len(large.clearAt)+1)

	d.Refilter()
	if s.base != 0 || s.next != 0 || len(s.entering)+len(s.clearAt)+len(s.released) != 0 {
		t.Fatal("retained membership after refilter")
	}
	if large.clearAt != nil || large.released != nil {
		t.Fatal("retained an oversized scroll window")
	}
	// Reopen the window on a different set of cues. Old links could
	// release the new rows before they even entered.
	cues := make([]Cue, 4)
	for i := range cues {
		cues[i].Start = int64(i * 25)
		cues[i].End = cues[i].Start + ScrollLifetime
	}
	d.placement.restart(cues, 0, true)
	s.collect(&d.placement, cues, 0, 640, 360, 2, false)
	if &s.clearAt[0] != events || cap(s.released[1]) == 0 || &s.released[1][:1][0] != small {
		t.Fatal("lost compact index storage")
	}
	if s.clearAt[3] != (clearanceBucket{}) || len(s.released[1]) != 0 || s.released[4] != nil {
		t.Fatal("stale events, bands or oversized storage")
	}
}

func TestPlacementGroupsAfterPartition(t *testing.T) {
	// Add rows out of order as with priority reservations. Reorder
	// each new group independently before growing and merging again.
	var groups placementGroups
	for _, count := range []int{1025, 83} {
		rows := make([]int, count)
		boxes := make([]plannedComment, count)
		for i := range rows {
			row := (71*i + 39) % count
			rows[i] = row
			boxes[row].Width = float32(12+row%29) + 0.5
			groups.add(row, boxes[row].Width)
			last := &groups.roots[len(groups.roots)-1]
			n := len(last.rows)
			if want := (i + 1) & -(i + 1); n != want {
				t.Fatalf("after row %d: merged %d rows, want %d", i, n, want)
			}
			want := (&placement{boxes: boxes}).summarizeGroup(slices.Clone(rows[i+1-n : i+1]))
			slices.Sort(want.rows)
			slices.Sort(last.rows)
			if !slices.Equal(last.rows, want.rows) || last.first != want.first || last.last != want.last ||
				last.minWidth != want.minWidth || last.maxWidth != want.maxWidth {
				t.Fatalf("after row %d: wrong group of %d rows", i, n)
			}
			if last.child[0] != nil || last.bands != nil {
				t.Fatalf("reused a stale child or coverage after row %d", i)
			}
			slices.Reverse(last.rows)
			last.child[0] = want
			last.bands = coverage{{Y: 1, delta: 1}, {Y: 3, delta: -1}}
		}
		groups.reset()
		if len(groups.rows) != 0 || len(groups.roots) != 0 {
			t.Fatal("kept active groups after restart")
		}
		for _, old := range groups.roots[:cap(groups.roots)] {
			if old.rows != nil || old.child[0] != nil || old.bands != nil {
				t.Fatal("retained a discarded group")
			}
		}
	}
}

func TestPlacementGroupBandsOnDemand(t *testing.T) {
	p := placement{boxes: []plannedComment{
		{position: Top, Box: Box{End: FixedLifetime, Width: 100}, band: verticalBand{1, 3}},
		{position: Top, Box: Box{End: FixedLifetime, Width: 90}, band: verticalBand{3, 5}},
	}}
	g := p.summarizeGroup([]int{0, 1})
	c := plannedComment{position: Bottom, Box: Box{Start: FixedLifetime, Width: 30}}
	g.collect(&p, c, 2, 640, 2)
	if g.bands != nil || len(p.edges) != 0 {
		t.Fatal("expired group built a vertical index")
	}
	c.Start--
	for range 2 {
		p.edges = p.edges[:0]
		g.collect(&p, c, 2, 640, 2)
		if !slices.Equal(p.edges, coverage{{Y: 1, delta: 1}, {Y: 5, delta: -1}}) {
			t.Fatalf("wrong merged bands: %+v", p.edges)
		}
	}
}

// Check coverage size rather than wall clock. Include nearby starts,
// where some earlier widths are clear but others still block the path.
func TestDanmakuFullBurstPlacement(t *testing.T) {
	for _, staggered := range []bool{false, true} {
		cues := make([]Cue, 15000)
		for i := range cues {
			var at int64
			if staggered {
				at = int64(i*400/len(cues)) * 10
			}
			cues[i] = Cue{Row: uint16(i), Start: at, End: at + ScrollLifetime}
		}
		d := Overlay{Width: 640, Height: 360}
		d.placement.restart(cues, 0, true)
		peak := 0
		for i, cue := range cues {
			w := float32(100)
			if staggered {
				w = float32(64+i*791%9100) / 8
			}
			b := d.placeCue(cues, i, Metrics{Width: w, Height: 26}, nil)
			if b.Row != cue.Row || b.End != cue.End || b.Y < 0 || b.Y+b.Height > d.Height {
				t.Fatalf("missing or clipped placement at %d: %+v", i, b)
			}
			peak = max(peak, len(d.placement.edges))
			if i >= 512 && peak >= i {
				t.Fatalf("re-expanded earlier captions at %d: %d edges", i, peak)
			}
		}
		t.Logf("%d boxes placed at 640x360, staggered=%t, peak %d vertical edges", len(cues), staggered, peak)
	}
}

// In the simultaneous case the short fixed labels start after the
// moving label has passed them. Wide labels still cross its path.
// The second case varies both times and widths.
func mixedFixedCues(n int, staggered bool) []plannedComment {
	items := make([]plannedComment, 2*n)
	for i := range n {
		start, at := int64(0), int64(3600)
		width, fixedWidth := float32(100), float32(48)
		if i%2 != 0 {
			fixedWidth = 624
		}
		if staggered {
			start = int64(i * 400 / n)
			at = 3400 + start
			width = float32(64 + i*31%310)
			fixedWidth = float32(16 + i*131%610)
		}
		items[i] = plannedComment{Box: Box{Start: start, End: start + ScrollLifetime, Width: width, Height: 26}}
		items[n+i] = plannedComment{position: Top, Box: Box{Start: at, End: at + FixedLifetime, Width: fixedWidth, Height: 26}}
	}
	return items
}

func TestDanmakuMixedFixedWidths(t *testing.T) {
	for _, staggered := range []bool{false, true} {
		sample := mixedFixedCues(96, staggered)
		want := individualPositions(640, 360, sample)
		for i, b := range placeMeasured(640, 360, sample...) {
			if b.Box != want[i].Box {
				t.Fatalf("staggered=%t row %d: indexed %+v, individual %+v", staggered, i, b.Box, want[i].Box)
			}
		}
		items := mixedFixedCues(15000/2, staggered)
		d, cues := measuredOverlay(640, 360, items)
		for i, cue := range cues {
			b := d.placeCue(cues, i, d.MeasureCue(cue), nil)
			if b.Row != cue.Row || b.Start != cue.Start || b.End != cue.End || b.Y < 0 || b.Y+b.Height > d.Height {
				t.Fatalf("lost or clipped mixed cue %d: %+v", i, b)
			}
		}
		if !staggered {
			// Later fixed labels query the whole moving group at once.
			for _, g := range d.placement.scrolling.roots {
				if g.child[0] != nil {
					t.Fatal("re-expanded identical moving paths")
				}
			}
			// Check the reverse query independently of the lookahead cap.
			// Each aggregate splits at most once into all-wide and
			// all-narrow groups. The paint list retains the input order.
			d.placement.edges = d.placement.edges[:0]
			for _, g := range d.placement.fixed.roots {
				g.collect(&d.placement, d.placement.boxes[0], len(cues), 640, 12)
				if len(g.rows) > 1 && (g.child[0] == nil || g.child[1] == nil || g.child[0].child[0] != nil || g.child[1].child[0] != nil ||
					g.child[0].maxWidth != 48 || g.child[1].minWidth != 624) {
					t.Fatalf("width partition failed for %d fixed captions", len(g.rows))
				}
			}
		}
		t.Logf("placed %d scrolling and %d fixed boxes, staggered=%t, %d fixed groups", len(cues)/2, len(cues)/2, staggered, len(d.placement.fixed.roots))
	}
}

// Start partway through a mixed stream so fixed captions must still
// account for moving predecessors, including the four priority slots.
func fixedSequence(n int) []plannedComment {
	items := make([]plannedComment, 128+n)
	for i := range items {
		at := int64(i * 10)
		c := plannedComment{Box: Box{
			Start: at, End: at + ScrollLifetime, Width: float32(120 + i%17*11), Height: float32(28 + i%4*4),
		}}
		if i >= 128 {
			c.position = Top
			c.Box = Box{Start: 2100, End: 2100 + FixedLifetime, Width: 175, Height: 44}
		} else if i%13 < 2 {
			c.position = Top
			c.End = at + FixedLifetime
		}
		items[i] = c
	}
	return items
}

func TestFixedRunMatchesFreshConflicts(t *testing.T) {
	items := fixedSequence(560)
	for i := 128; i < len(items); i++ {
		c := &items[i]
		c.Height = 21.25 + float32(i%7)*4.5
		if i%2 == 0 {
			c.position = Bottom
		}
		if i%19 == 0 {
			c.Width = 930
		}
		if i%31 == 0 {
			c.Height = 540
		}
		if i%41 == 0 {
			c.Width = 0
		}
		if i >= 420 {
			c.Start += 1200
			c.End += 1200
		}
	}
	d, cues := measuredOverlay(960, 540, items)
	ref, _ := measuredOverlay(960, 540, items)
	for pass := range 2 {
		d.placement.restart(cues, 0, true)
		ref.placement.restart(cues, 0, true)
		if d.placement.fixedNext != 0 {
			t.Fatal("retained an eligible fixed row after restart")
		}
		used := false
		for i, cue := range cues {
			// Stop partway through a valid run to exercise restart.
			if pass == 0 && i == 201 {
				if d.placement.fixedNext != i {
					t.Fatal("no run pending at restart")
				}
				break
			}
			ref.placement.fixedNext = 0
			m := d.MeasureCue(cue)
			got := d.placeCue(cues, i, m, nil)
			want := ref.placeCue(cues, i, m, nil)
			if got != want {
				t.Fatalf("pass %d row %d: got %+v, want %+v", pass, i, got, want)
			}
			used = used || len(d.placement.fixedRun) != 0
		}
		if !used {
			t.Fatal("did not retain any fixed conflicts")
		}
	}
}

func TestFixedRunRechecksChangedCrossings(t *testing.T) {
	// At 3 seconds the moving label has cleared the center but still
	// crosses a wide fixed label. Its full-height band then blocks all
	// gaps for the wide caption and none for the two narrower ones.
	const width, height = 960, 100
	p := placement{boxes: make([]plannedComment, 4)}
	p.boxes[0] = plannedComment{Box: Box{Width: 100, Height: height, End: ScrollLifetime}, band: verticalBand{0, height}, position: Scroll}
	p.scrolling.add(0, 100)
	cues := make([]Cue, 4)
	for i := 1; i < len(cues); i++ {
		cues[i] = Cue{Start: 3000, End: 3000 + FixedLifetime, Style: Style{Position: Top}}
	}
	p.place(cues, 1, 1, Metrics{Width: 900, Height: 10}, width, height)
	if p.noFit[0] != 10 {
		t.Fatalf("no overflow for wide caption: %v", p.noFit)
	}
	for i := 2; i < 4; i++ {
		b := p.place(cues, i, i, Metrics{Width: 100, Height: 10}, width, height)
		if b.Y != float32((i-1)*12) {
			t.Fatalf("row %d did not regain its outline margin at y=%g", i, b.Y)
		}
	}
}

func TestLeastOverlapMirroredRounding(t *testing.T) {
	// A reflected bottom reservation can reach just past zero after
	// float32 addition and subtraction. The first legal minimum is zero.
	p := placement{edges: []overlapEdge{{Y: -0x1p-16, delta: 1}, {Y: 164.00581, delta: -1}}}
	if y := p.leastOverlap(34.39009, 129.61572); y != 0 {
		t.Fatalf("reflected band moved label to y=%g", y)
	}
}

// Fractional boundaries on an eighth-pixel grid let the test score every
// possible minimum independently of the scan. The first minimum wins.
func TestLeastOverlapFractionalEdges(t *testing.T) {
	const height = 8
	bands := []verticalBand{
		{-0x1p-16, 2}, {0, 3.125}, {0.25, 4}, {1, 8.125},
		{2, 4.125}, {3.125, 5}, {4.125, 7.75}, {6, 8},
	}
	var p placement
	for mask := 0; mask < 1<<len(bands); mask++ {
		p.edges = p.edges[:0]
		p.addBand(0.125, 7.375, false)
		for i, b := range bands {
			if mask&(1<<i) != 0 {
				p.addBand(b.top, b.bottom, true)
			}
		}
		for _, h := range []float32{0.125, 2, 3.125, 4, 5.75, 8} {
			best, least := float32(0), float32(height*len(bands)+1)
			for y := float32(0); y <= height-h; y += 0.125 {
				cost := float32(0)
				for i, b := range bands {
					if mask&(1<<i) != 0 {
						cost += max(0, min(y+h, b.bottom)-max(y, b.top))
					}
				}
				if cost < least {
					best, least = y, cost
				}
			}
			if y := p.leastOverlap(h, height-h); y != best {
				t.Fatalf("mask %08b height %g: got y=%g, want %g", mask, h, y, best)
			}
		}
	}
}

func TestFixedRunKeepsOptionalMargin(t *testing.T) {
	// Adding a fixed caption cancels a hard boundary at y=40. The
	// optional margin of a moving label still begins there.
	bands := coverage{{Y: 0, delta: 1}, {Y: 40, delta: -1, extra: 1}, {Y: 80, extra: -1}}
	bands.add(verticalBand{40, 80}, 1)
	want := coverage{{Y: 0, delta: 1}, {Y: 40, extra: 1}, {Y: 80, delta: -1, extra: -1}}
	if !slices.Equal(bands, want) {
		t.Fatalf("got %v, want %v", bands, want)
	}
}

// A single second of entrances. The fixed captions have been fitted
// from different original lengths to the same width. Count merged edges
// independently of runner speed and ensure every painted height is exact.
func TestDanmakuFittedHeightBound(t *testing.T) {
	for _, n := range []int{4000, 8000, 15000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			items := make([]plannedComment, n)
			for i := range items {
				at := int64(i * 1000 / n)
				c := &items[i]
				c.Box = Box{Start: at, End: at + ScrollLifetime, Width: 100, Height: 26}
				if i%2 == 1 {
					c.position = Top
					if i%4 == 3 {
						c.position = Bottom
					}
					c.Width, c.Height = 636, 26*636/(680+float32(i)/8)
					c.End = at + FixedLifetime
				}
			}
			d, cues := measuredOverlay(640, 360, items)
			peak := 0
			for i, cue := range cues {
				b := d.placeCue(cues, i, d.MeasureCue(cue), nil)
				band := d.placement.boxes[i].band
				if b.Row != cue.Row || b.Start != cue.Start || b.End != cue.End || b.Width != items[i].Width ||
					b.Height != items[i].Height || b.Y < 0 || b.Y+b.Height > d.Height {
					t.Fatalf("lost or changed label %d: %+v", i, b)
				}
				if band.top > b.Y || band.bottom < b.Y+b.Height || i < exactReservations &&
					(band.top != b.Y || band.bottom != b.Y+b.Height) {
					t.Fatalf("bad reservation %d: %+v for %+v", i, band, b)
				}
				peak = max(peak, len(d.placement.edges))
			}
			// Two exact endpoints per initial reservation and at most
			// one additional set of shared boundaries in this lifetime.
			if peak > 3*exactReservations+1 {
				t.Fatalf("%d fitted heights expanded to %d edges", n/2, peak)
			}
			t.Logf("%d placements with %d fitted heights: peak %d edges", n, n/2, peak)
			if n == 15000 {
				want := slices.Clone(d.placement.boxes)
				first := d.placement.restart(cues, 999, true)
				for i := first; i < n; i++ {
					d.placeCue(cues, i, d.MeasureCue(cues[i]), nil)
				}
				if first != 0 || !slices.Equal(want, d.placement.boxes) {
					t.Fatal("cold placement did not reproduce the full burst")
				}
			}
		})
	}
}

// At the common midpoint all earlier reservations block, including fixed
// captions whose entrance was delayed by the scrolling lead.
func TestCommonCenterMatchesIndividualPriority(t *testing.T) {
	var items []plannedComment
	for i := range 120 {
		c := plannedComment{Box: Box{Row: uint16(i), Width: float32(20 + i%73), Height: float32(12 + i%37), End: ScrollLifetime}}
		if i >= 80 {
			c.position = Top
			if i%2 == 0 {
				c.position = Bottom
			}
			c.Start = 1000
			c.End = c.Start + FixedLifetime
		}
		items = append(items, c)
	}
	d, cues := measuredOverlay(640, 360, items)
	if !d.placement.burst {
		t.Fatal("did not use common coverage")
	}
	want := individualPositions(640, 360, items)
	for i, c := range cues {
		if got := d.placeCue(cues, i, d.MeasureCue(c), nil); got != want[i].Box {
			t.Fatalf("%d: %+v want %+v", i, got, want[i].Box)
		}
	}
	cues[79].Start++
	if commonCenter(cues) {
		t.Fatal("different scrolling starts require a motion index")
	}
	cues[79].Start--
	cues[119].Start = ScrollLifetime/2 + 1
	if commonCenter(cues) {
		t.Fatal("fixed caption enters after midpoint")
	}
}

func TestBurstOverflowStillFitsSmallLabels(t *testing.T) {
	p := placement{burst: true}
	p.addBand(0, 47, true)
	p.addBand(53, 100, true)
	p.chooseY(7, 100, Scroll)
	if p.noFit != [2]float32{7, 0} {
		t.Fatalf("remembered heights %v", p.noFit)
	}
	// A smaller label fits in the remaining gap with room for the outline.
	if y := p.chooseY(2, 100, Top); y != 49 {
		t.Fatalf("smaller label at %v, want 49", y)
	}
	p.chooseY(8, 100, Bottom)
	if p.noFit != [2]float32{7, 8} {
		t.Fatalf("search directions interfered: %v", p.noFit)
	}
	p.restart(nil, 0, true)
	if p.noFit != [2]float32{} {
		t.Fatal("kept an overflow threshold after a restart")
	}
}

func TestGroupScratchAcrossCuts(t *testing.T) {
	var p placement
	first := p.groups.next()
	first.rows = []int{2, 7}
	first.child[0] = p.groups.next()
	first.bands = p.groups.reserve(2)
	first.bands.add(verticalBand{1, 2}, 1)
	other := p.groups.reserve(2)
	other.add(verticalBand{4, 7}, 1)
	// A band may grow beyond the hint during a merge.
	first.bands.add(verticalBand{9, 10}, 1)
	if !slices.Equal(other, coverage{{Y: 4, delta: 1}, {Y: 7, delta: -1}}) {
		t.Fatal("growing a band overwrote another group")
	}

	// Keep references live past the last pooled block. Extra requests
	// must fall back to fresh storage, never wrap around to earlier rows.
	var nodes []*placementGroup
	for i := range maxGroupBlocks*groupBlock + 4 {
		node := p.groups.next()
		node.first = i
		node.bands = p.groups.reserve(2 * coverageHintRows)
		node.bands.add(verticalBand{float32(i), float32(i + 1)}, 1)
		nodes = append(nodes, node)
	}
	for i, node := range nodes {
		if node.first != i || len(node.bands) != 2 || node.bands[0].Y != float32(i) {
			t.Fatalf("node or coverage reused too soon at %d", i)
		}
	}
	if len(p.groups.nodes) != maxGroupBlocks || len(p.groups.edges) != maxGroupBlocks {
		t.Fatal("scratch exceeded or failed to use the bounded blocks")
	}
	p.restart(nil, 0, false)
	if len(first.rows) != 2 || first.child[0] == nil || len(first.bands) != 4 {
		t.Fatal("cleared active groups during a same-interval seek")
	}
	p.restart(nil, 0, true)
	if p.groups.next() != first || first.rows != nil || first.child[0] != nil || first.bands != nil {
		t.Fatal("a new interval must reuse empty nodes")
	}
	if bands := p.groups.reserve(2); len(bands) != 0 || cap(bands) != 2 {
		t.Fatal("retained coverage after a cut")
	}
}
