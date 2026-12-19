package commenttext

import (
	"strings"
	"testing"
	"unsafe"
)

func TestDanmakuPreservesCommentArt(t *testing.T) {
	if got := Overlay("　歌詞  A\r\n  B\tC\x00"); got != "　歌詞  A\n  B　C" {
		t.Fatalf("%q", got)
	}
	if got := Overlay("\x00　"); got != "" {
		t.Fatalf("control-only: %q", got)
	}
	if got := Overlay(strings.Repeat("歌", 500)); len([]rune(got)) != 240 {
		t.Fatalf("unbounded body: %d", len([]rune(got)))
	}
	if got := Overlay(strings.Repeat("a\n", 30)); strings.Count(got, "\n") != 11 {
		t.Fatalf("unbounded lines: %d", strings.Count(got, "\n"))
	}
}

func TestListText(t *testing.T) {
	if got := List(strings.Repeat("字", 5000)); len([]rune(got)) != 4097 || !strings.HasSuffix(got, "…") {
		t.Fatal("list truncation was silent or unbounded")
	}
	if got := List("a\r\nb\x00\t終端"); got != "a\nb　終端" {
		t.Fatalf("unsafe or broken list text: %q", got)
	}
}

func TestListTruncationMarker(t *testing.T) {
	full := strings.Repeat("字", 4096)
	if got := List(full + "\x00"); got != full {
		t.Fatal("discarded controls should not mark the text as truncated")
	}
	lines := strings.Repeat("行\n", 63) + "末尾"
	if got := List(lines + "\r\n次"); got != lines+"…" {
		t.Fatal("missing truncation marker at the line limit")
	}
}

func TestLineBreaksAtLimits(t *testing.T) {
	if got := List("先頭\r\r\n\r続き\n\r末尾"); got != "先頭\n\n\n続き\n\n末尾" {
		t.Errorf("consecutive CR and CRLF breaks: %q", got)
	}
	// The LF after the final CR is part of the last allowed rune.
	full := strings.Repeat("あ", 4095)
	if List(full+"\r\n\x00") != full+"\n" || List(full+"\r\n次") != full+"…" {
		t.Error("CRLF at the rune limit changed the truncation marker")
	}
	if List(strings.Repeat("行\r\n", 63)+"末尾\r\n次") != strings.Repeat("行\n", 63)+"末尾…" {
		t.Error("wrong list line count or marker")
	}
	if Overlay(strings.Repeat("行\r\n", 11)+"末尾\r\n次") != strings.Repeat("行\n", 11)+"末尾" {
		t.Error("wrong overlay line count")
	}
}

func TestListAndOverlayShortText(t *testing.T) {
	for _, tc := range []struct {
		name, input, list, overlay string
	}{
		{"spacing", "　あ！  b\n c\n", "　あ！  b\n c\n", "　あ！  b\n c\n"},
		{"blank", " 　\n \n", "", ""},
		{"controls", "A\tB\r\n\rC\u0080\x00D", "A　B\n\nCD", "A　B\n\nCD"},
		{"invalid UTF-8", "あ\xffい\xef\xbf\xbd", "あ�い�", "あ�い�"},
		{"overlay maximum", strings.Repeat("a", 240), strings.Repeat("a", 240), strings.Repeat("a", 240)},
		{"overlay overflow", strings.Repeat("あ", 241), strings.Repeat("あ", 241), strings.Repeat("あ", 240)},
		{"line limit", strings.Repeat("x\n", 12), strings.Repeat("x\n", 12), strings.Repeat("x\n", 11) + "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := List(tc.input)
			if list != tc.list {
				t.Errorf("list = %q, want %q", list, tc.list)
			}
			if overlay := Overlay(list); overlay != tc.overlay {
				t.Errorf("overlay = %q, want %q", overlay, tc.overlay)
			}
			if overlay := OverlayForList(list); overlay != tc.overlay {
				t.Errorf("overlay for list = %q, want %q", overlay, tc.overlay)
			}
		})
	}
}

func TestShortTextReusesStorageAndTruncationDropsOriginal(t *testing.T) {
	short := strings.Clone("　さくら  \nコメント")
	if list := List(short); unsafe.StringData(list) != unsafe.StringData(short) ||
		unsafe.StringData(Overlay(list)) != unsafe.StringData(short) {
		t.Fatal("plain short text was copied")
	}
	large := strings.Repeat("あ", 1<<18)
	if got := Overlay(large); len(got) != 240*3 || unsafe.StringData(got) == unsafe.StringData(large) {
		t.Fatal("truncation retained the large original storage")
	}
}

func FuzzFormatMatchesRewrite(f *testing.F) {
	for _, s := range []string{strings.Repeat("界", 241), strings.Repeat("あ", 4096) + "\x00", strings.Repeat("行\n", 64), "\t\r\n\n\r", "\xff\x00  \n", "　歌詞　🎵"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Keep the original two-pass normalization as the reference.
		normalized := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
		list := List(s)
		if list != rewrite(normalized, 4096, 64, true) || Overlay(s) != rewrite(normalized, 240, 12, false) ||
			OverlayForList(list) != Overlay(list) {
			t.Fatal("fast path changed formatted text")
		}
	})
}
