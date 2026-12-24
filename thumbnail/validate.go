// Package thumbnail provides validation of image metadata before decoding.
// Transport, URL allowlists, caching and display size remain consumer policy.
package thumbnail

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"slices"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// Limits describes consumer-specific validation policy. MaxDimension is
// required; MaxPixels == 0 and empty Formats mean no additional restrictions.
type Limits struct {
	MaxDimension int
	MaxPixels    int
	Formats      []string
}

// ValidConfig validates dimensions and format without allocating decoded pixels.
func (l Limits) ValidConfig(info image.Config, kind string) bool {
	if info.Width <= 0 || info.Height <= 0 || l.MaxDimension <= 0 ||
		info.Width > l.MaxDimension || info.Height > l.MaxDimension || l.MaxPixels < 0 {
		return false
	}
	if l.MaxPixels > 0 && info.Width > l.MaxPixels/info.Height {
		return false
	}
	return len(l.Formats) == 0 || slices.Contains(l.Formats, kind)
}

// Validate only decodes header metadata. Callers continue to own cancellation,
// encoded byte limits and full bitmap decoding.
func (l Limits) Validate(data []byte) bool {
	info, kind, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && l.ValidConfig(info, kind)
}
