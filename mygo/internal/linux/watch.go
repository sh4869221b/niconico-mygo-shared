//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/inotify"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return inotify.New(notify)
}
