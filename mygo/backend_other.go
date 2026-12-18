//go:build !(darwin && !ios) && !(linux && !android && (amd64 || arm64)) && !(windows && (amd64 || arm64)) && !js && !ios && !android

package mygo

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/unsupported"
)

func newBackend() platform.Backend { return unsupported.New() }
