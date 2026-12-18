// Package playback formats media times and computes picture geometry.
package playback

import (
	"strconv"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/ui"
)

// FormatDuration shows a dash for an unknown or zero duration.
func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	return FormatTime(d)
}

// FormatTime formats elapsed time as m:ss or h:mm:ss.
func FormatTime(d time.Duration) string {
	s := int(max(0, d) / time.Second)
	if s >= 3600 {
		var buf [24]byte
		text := strconv.AppendInt(buf[:0], int64(s/3600), 10)
		text = appendClockField(text, s/60%60)
		return string(appendClockField(text, s%60))
	}
	return FormatMinutes(s)
}

// FormatMinutes keeps total minutes for non-negative catalog lengths in seconds.
func FormatMinutes(s int) string {
	var buf [24]byte
	return string(appendClockField(strconv.AppendInt(buf[:0], int64(s/60), 10), s%60))
}

func appendClockField(dst []byte, n int) []byte {
	return append(dst, ':', '0'+byte(n/10), '0'+byte(n%10))
}

// VideoBounds centers the picture inside r without changing the aspect ratio.
func VideoBounds(r ui.Rect, w, h int) ui.Rect {
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return r
	}
	scale := min(r.W/float32(w), r.H/float32(h))
	width, height := float32(w)*scale, float32(h)*scale
	return ui.Rect{X: r.X + (r.W-width)/2, Y: r.Y + (r.H-height)/2, W: width, H: height}
}
