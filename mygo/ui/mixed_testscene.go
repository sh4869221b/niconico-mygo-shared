//go:build mygo_danmaku_render

package ui

import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"

// LastTestScene exposes the just-rendered glyphs to the comparison build.
func (t *Tester) LastTestScene() *scene.Scene { return t.h.last }
