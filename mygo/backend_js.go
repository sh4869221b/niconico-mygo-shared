//go:build js

package mygo

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/web"
)

func newBackend() platform.Backend { return web.New() }
