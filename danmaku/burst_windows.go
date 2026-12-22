//go:build amd64 || arm64

package danmaku

// Keep batches short so Extent still finds the newly shaped layouts.
// Only prime admitted cues, leaving the start and lookahead budgets intact.
func (d *Overlay) primeBatch(cues []Cue, ms int64, start *StartMetrics) int {
	if len(cues) < 16 || cues[15].Start > ms {
		return len(cues)
	}
	size := cues[0].Style.Size
	var bodies [32]string
	i, n := 0, 0
	for i < len(bodies) && i < len(cues) {
		c := cues[i]
		if c.Style.Size != size || c.Start > ms {
			break
		}
		i++
		if c.End <= d.placement.cut {
			continue
		}
		k := c.MeasureKey()
		if _, ok := d.CachedMeasure(k); ok {
			continue
		}
		if _, ok := start.Lookup(c, k); ok {
			continue
		}
		if _, ok := d.Prewarm.Prepared[k]; ok {
			continue
		}
		bodies[n] = c.Body
		n++
	}
	if n >= 8 {
		px := size * float32(EffectiveFontSize(d.FontSize)) / DefaultFontSize
		d.labels.PrimeLabels(bodies[:n], Font(max(6, px*d.Height/360)))
	}
	return i
}
