//go:build !(linux && !android && (amd64 || arm64)) && !darwin && !(windows && (amd64 || arm64)) && !js

package video

import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/media"

func newEngine(source) (media.Engine, error) { return nil, ErrUnsupported }
