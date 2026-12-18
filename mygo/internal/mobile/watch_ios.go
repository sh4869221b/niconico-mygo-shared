//go:build ios

package mobile

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/kqueue"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return kqueue.New(notify)
}
