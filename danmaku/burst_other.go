//go:build !windows || (!amd64 && !arm64)

package danmaku

func (d *Overlay) primeBatch(cues []Cue, ms int64, start *StartMetrics) int { return len(cues) }
