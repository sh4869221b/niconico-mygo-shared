package thumbnail

import (
	"bytes"
	"image"
	"image/gif"
	"image/png"
	"testing"
)

func TestConsumerThumbnailPolicies(t *testing.T) {
	niconeon := Limits{MaxDimension: 2048, MaxPixels: 2 << 20, Formats: []string{"jpeg", "png", "webp"}}
	desktop := Limits{MaxDimension: 1920}
	for _, tc := range []struct {
		w, h              int
		kind              string
		niconeon, desktop bool
	}{
		{640, 360, "png", true, true},
		{640, 360, "gif", false, true},
		{2048, 100, "jpeg", true, false},
		{1920, 1920, "webp", false, true},
		{2048, 1024, "png", true, false},
		{2048, 1025, "png", false, false},
		{0, 360, "jpeg", false, false},
		{-1, 360, "jpeg", false, false},
	} {
		cfg := image.Config{Width: tc.w, Height: tc.h}
		if got := niconeon.ValidConfig(cfg, tc.kind); got != tc.niconeon {
			t.Errorf("Niconeon: %+v got %v", tc, got)
		}
		if got := desktop.ValidConfig(cfg, tc.kind); got != tc.desktop {
			t.Errorf("Desktop: %+v got %v", tc, got)
		}
	}
	for _, data := range [][]byte{nil, []byte("not an image")} {
		if niconeon.Validate(data) || desktop.Validate(data) {
			t.Fatal("malformed input accepted")
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if !niconeon.Validate(buf.Bytes()) || !desktop.Validate(buf.Bytes()) {
		t.Fatal("valid PNG rejected")
	}
	buf.Reset()
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if niconeon.Validate(buf.Bytes()) || !desktop.Validate(buf.Bytes()) {
		t.Fatal("consumer GIF restrictions changed")
	}
}
