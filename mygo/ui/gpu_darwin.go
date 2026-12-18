//go:build darwin

package ui

import (
	"errors"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/gpu/metal"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Layer == 0 {
		return nil, errors.New("the surface has no layer")
	}
	return metal.New(n.Layer)
}
