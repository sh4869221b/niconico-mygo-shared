//go:build !windows && !darwin && !(linux && !android && (amd64 || arm64)) && !js && !android

package ui

import (
	"errors"

	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func newGPURenderer(platform.SurfaceNative) (gpuRenderer, error) {
	return nil, errors.New("no GPU renderer for this platform yet")
}
