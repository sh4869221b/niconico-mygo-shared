package danmaku

import (
	"slices"
	"testing"
)

func TestPlacementPriorityUsesOnlyRequestedDimensions(t *testing.T) {
	cues := []Cue{movieCue(Scroll, 0), movieCue(Scroll, 5)}
	for i := 0; i < 6; i++ {
		c := movieCue(Top, 100*int64(i+1))
		c.Row = uint16(i + 2)
		cues = append(cues, c)
	}
	var p placement
	p.restart(cues, 0, true)
	var measured []uint16
	metrics := Metrics{Width: 90, Height: 20}
	reserve := func(c Cue) Metrics {
		measured = append(measured, c.Row)
		return metrics
	}
	// The second moving label sees the same four priority slots, even
	// though all their dimensions are now cached. Later rows wait.
	for i := range 2 {
		p.admit(cues, i, metrics, 640, 360, reserve)
	}
	if !slices.Equal(measured, []uint16{2, 3, 4, 5}) {
		t.Fatalf("reserved rows %v", measured)
	}
	for i := 2; i < 6; i++ {
		box := p.boxes[i].Box
		if box.End == 0 || p.boxes[i].visited {
			t.Fatalf("unexpected admission of future row %d", i)
		}
		if got := p.admit(cues, i, metrics, 640, 360, nil); got != box || !p.boxes[i].visited {
			t.Fatalf("lost reserved row %d", i)
		}
	}
	if p.boxes[6].End != 0 || p.boxes[7].End != 0 {
		t.Fatal("reservation went past four fixed captions")
	}
}

func TestGlyphBudgetCountAndScratch(t *testing.T) {
	cues := make([]Cue, burstBatch+1)
	for i := range cues {
		cues[i] = movieCue(Scroll, 0)
		cues[i].Body = "あい"
	}
	cues[0].End = 10
	cues[burstBatch].Start = 11
	count, hint := burstSize(cues, 10)
	if count != burstBatch-1 || hint != 4*count {
		t.Fatal(count, hint)
	}
	if n, g := burstSize(cues[:burstBatch-1], 10); n != 0 || g != 0 {
		t.Fatal(n, g)
	}
	b := glyphBudget{base: hint, older: 2}
	for i := range burstBatch {
		b.admit(cues[i].Style.Position, cues[i].Body, 80, 640)
	}
	if !b.needsScrollingHint() || b.estimate(nil, 10) != hint {
		t.Fatal(b)
	}
}
