//go:build amd64 || arm64

package text

import (
	"fmt"
	"reflect"
	"testing"
)

func TestPrimeLabelParagraphs(t *testing.T) {
	for _, size := range []float32{11.75, 26, 39, 78} {
		s := New()
		st := Style{Family: "Arial", Size: size, Weight: 700, Lang: "ja", LineHeight: 1.15}
		var names []string
		for i := 0; i < 12; i++ {
			names = append(names, fmt.Sprintf("弾幕 %04d", i))
		}
		names = append(names, "Hello", "あいう", "仮名Aの字", "fit ffi", "a b ", " No", "11.55", "xの中A", "XあXあXあXあXあX", "kana漢", "仮名Aの字", "A V", "a\nb", "אבג", "素晴らしい!", "A\tC", "☆", "🙂")
		s.PrimeLabels(names, st)
		hits := 0
		for i, body := range names {
			p := Params{Text: body, Style: st, KeepSpaces: true}
			c := s.layouts[p]
			if c == nil {
				if i < 12 {
					t.Errorf("no layout cached for label %d", i)
				}
				continue
			}
			if !simpleLabel(body) || mayBeNumber([]rune(body), st, nil, false) {
				t.Errorf("unexpected cached layout for %q", body)
			}
			hits++
			want := s.layout(p)
			if !reflect.DeepEqual(c.layout, want.layout) {
				t.Errorf("%q %.2f got %+v, wanted %+v", body, size, c.layout.Lines, want.layout.Lines)
			}
		}
		if hits < 12 {
			t.Fatalf("unexpectedly few primed layouts: %d", hits)
		}
		s.CloseEngine()
	}
}
