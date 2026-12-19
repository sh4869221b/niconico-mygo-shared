package danmaku

import (
	"cmp"
	"slices"
	"testing"
)

func TestCuesReusableCommandBuffer(t *testing.T) {
	// A command at the end of a list longer than the snapshots still counts.
	long := make([]string, 65)
	long[len(long)-1] = "shita"
	rows := [][]string{
		{"ue"}, {"shita"}, {"ue"}, {"naka"}, {"big", "red"}, nil,
		{"small"}, {"184", "184", "184", "184", "184", "184", "184", "184", "ue"},
		long, {"shita"}, {"small"}, {"ue"},
	}
	for _, period := range []int{1, 2} {
		var slots [2][65]string
		call := 0
		got := Cues(rows, func(r *[]string) (string, int64, []string) {
			dst := slots[call%period][:len(*r)]
			call++
			copy(dst, *r)
			return "歌", 1000, dst
		})
		if len(got) != len(rows) {
			t.Fatalf("got %d cues, want %d", len(got), len(rows))
		}
		for _, c := range got {
			if want := ParseStyle(rows[c.Row]); c.Style != want {
				t.Fatalf("row %d with %d buffers: got %+v, want %+v", c.Row, period, c.Style, want)
			}
		}
	}
}

func entranceRows(n, fixed int, step int64) []timedComment {
	rows := make([]timedComment, n)
	top, bottom := []string{"ue", "big"}, []string{"shita"}
	for i := range rows {
		row := &rows[i]
		row.Body, row.VposMs = "日本語 OK！", int64(i)*step
		if i%13 < fixed {
			row.Commands = top
			if i%2 == 1 {
				row.Commands = bottom
			}
		}
	}
	return rows
}

func TestCuesAcrossFixedRunsAndBursts(t *testing.T) {
	// Frequent fixed captions reuse the buffer. A later burst spills
	// after some of its entries have already been emitted. Blank rows
	// leave holes in the source IDs even when entrance times coincide.
	rows := entranceRows(2048, 12, 25)
	var want []Cue
	for i := range rows {
		row := &rows[i]
		if i >= 900 && i < 1050 {
			row.VposMs = 22500
		}
		if i%37 == 0 {
			row.Body = ""
			continue
		}
		style := ParseStyle(row.Commands)
		start := row.VposMs
		if style.Position == Scroll {
			start -= ScrollLeadMS
		}
		want = append(want, Cue{Body: row.Body, Start: start, End: row.VposMs + FixedLifetime, Style: style, Row: uint16(i)})
	}
	slices.SortStableFunc(want, func(a, b Cue) int { return cmp.Compare(a.Start, b.Start) })
	got := makeDanmakuCues(rows)
	if len(got) != len(want) {
		t.Fatalf("got %d cues, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entrance %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func BenchmarkCuePreparation(b *testing.B) {
	for _, tc := range []struct {
		name  string
		fixed int
		step  int64
	}{
		{"Mixed", 2, 25}, {"MostlyFixed", 12, 25}, {"Burst", 2, 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := entranceRows(15000, tc.fixed, tc.step)
			b.ReportAllocs()
			for b.Loop() {
				if got := makeDanmakuCues(rows); len(got) != len(rows) {
					b.Fatal(len(got))
				}
			}
		})
	}
}
