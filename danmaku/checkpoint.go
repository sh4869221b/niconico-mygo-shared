package danmaku

// Keep only complete, expensive placement intervals. The existing cuts
// are the boundaries where placement restarts from every survivor. Within
// one interval every subsequent box is already known, so no copy of the
// mutable collision indexes or UI-owned text resources is needed.
const (
	minCheckpointRows = 512
	maxCheckpointRows = 16384 // < 1 MiB of numeric slots on 64-bit builds
	maxCheckpoints    = 8
)

type checkpoint struct {
	cut   int64
	first int
	boxes []plannedComment
}

type checkpoints struct {
	recent []checkpoint
	rows   int
}

func (c *checkpoints) save(p *placement, cues []Cue, next int) {
	if next < minCheckpointRows || next < len(cues) && (p.nextCut == 0 || cues[next].Start < p.nextCut) {
		return
	}
	for _, s := range c.recent {
		if s.cut == p.cut {
			return
		}
	}
	first := firstEntrance(cues, p.cut-ScrollLifetime+1)
	count := next - first
	if count < minCheckpointRows || count > maxCheckpointRows {
		return
	}
	// A seek may have skipped an earlier part of this interval.
	// Partial snapshots cannot support a later forward continuation.
	for i := first; i < next; i++ {
		if cues[i].End > p.cut && (!p.boxes[i].visited || p.boxes[i].End == 0) {
			return
		}
	}
	for len(c.recent) >= maxCheckpoints || c.rows+count > maxCheckpointRows {
		c.rows -= len(c.recent[0].boxes)
		copy(c.recent, c.recent[1:])
		c.recent[len(c.recent)-1] = checkpoint{}
		c.recent = c.recent[:len(c.recent)-1]
	}
	boxes := make([]plannedComment, count)
	copy(boxes, p.boxes[first:next])
	c.recent = append(c.recent, checkpoint{p.cut, first, boxes})
	c.rows += count
}

func (c *checkpoints) restore(p *placement) bool {
	for _, s := range c.recent {
		if s.cut == p.cut {
			copy(p.boxes[s.first:], s.boxes)
			return true
		}
	}
	return false
}
