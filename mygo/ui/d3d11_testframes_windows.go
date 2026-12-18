//go:build mygo_danmaku_render

package ui

import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/gpu/d3d11"

// NewTestFrames exposes the offscreen Windows renderer to the player's
// synthetic playback tests. It is absent from normal and release builds.
func NewTestFrames(width, height int) (*d3d11.Frames, error) {
	return d3d11.NewFrames(width, height)
}
