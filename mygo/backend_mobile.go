//go:build ios || android

package mygo

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/mobile"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func newBackend() platform.Backend { return mobile.New() }
