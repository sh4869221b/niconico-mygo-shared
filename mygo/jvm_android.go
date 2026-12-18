package mygo

import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/mobile"

func javaVM() uintptr { return mobile.JavaVM() }

func androidContext() uintptr { return mobile.AppContext() }
