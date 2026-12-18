//go:build darwin && !ios

package mygo

import (
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/darwin"
	"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/platform"
)

func newBackend() platform.Backend { return darwin.New() }

func enableNotificationSenders() { darwin.EnableNotificationSenders() }

func linkNotificationImages() { darwin.LinkNotificationImages() }

func linkContentRules() { darwin.LinkContentRules() }

func linkDownloadControls(progress platform.DownloadProgress) func(platform.Page, string, string, platform.DownloadAction) error {
	return darwin.LinkDownloadControls(progress)
}

func linkNowPlaying() { darwin.LinkNowPlaying() }

func linkMenuIcons() { darwin.LinkMenuIcons() }

func linkContextMenus() { darwin.LinkContextMenus() }
