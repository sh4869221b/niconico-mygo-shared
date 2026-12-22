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

func TestPrimeLabelsWarmAndFallback(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	style := Style{Family: "Arial", Lang: "ja", Size: 24, Weight: 700}
	bodies := []string{"一", "二", "三", "四", "五", "六", "七", "七", "a\tb", "a\nb", "🙂"}
	s.PrimeLabels(bodies, style)
	if len(s.layouts) != 0 {
		t.Fatal("duplicates and unsupported labels counted towards the minimum")
	}
	bodies = append(bodies, "八")
	s.PrimeLabels(bodies, style)
	if len(s.layouts) != 8 {
		t.Fatalf("got %d layouts for eight distinct labels", len(s.layouts))
	}
	made := s.made
	s.PrimeLabels(bodies, style)
	if s.made != made {
		t.Fatal("warm batch was shaped again")
	}
}

func TestPrimeMixedScriptBatches(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	style := Style{Family: "Arial", Lang: "ja", Size: 31.5, Weight: 700, LineHeight: 1.15}
	parts := []string{"あ", "木", "ン", "aV", "!? ", "www", " ", "0", "fi", "日A日A日A日", "abc123", "XYZ"}
	var labels []string
	for _, left := range parts {
		for _, right := range parts {
			labels = append(labels, left+right)
		}
	}
	for len(labels) > 0 {
		n := min(32, len(labels))
		s.PrimeLabels(labels[:n], style)
		for _, body := range labels[:n] {
			p := Params{Text: body, Style: style, KeepSpaces: true}
			if c := s.layouts[p]; c != nil && !reflect.DeepEqual(c.layout, s.layout(p).layout) {
				t.Errorf("layout differs for %q", body)
			}
		}
		labels = labels[n:]
	}
}
