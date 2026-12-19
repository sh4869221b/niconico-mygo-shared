package danmaku

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/sh4869221b/niconico-mygo-shared/commenttext"
)

// Cue is visible during [Start, End) in milliseconds. Row indexes the input,
// including rows skipped because their overlay text was blank.
type Cue struct {
	Body       string
	Start, End int64
	Style      Style
	Row        uint16
}

// CommentTime undoes the entrance lead for the reading list and density graph.
func (c Cue) CommentTime() time.Duration {
	ms := c.Start
	if c.Style.Position == Scroll {
		ms += ScrollLeadMS
	}
	return time.Duration(ms) * time.Millisecond
}

// Cues converts normalized rows to stable entrance order. fields returns
// list text, recorded milliseconds and commands. It may reuse the command
// slice on the next call. The two apps retain at most 15,000 rows.
// Larger inputs must still fit the uint16 row index.
func Cues[T any](rows []T, fields func(*T) (string, int64, []string)) []Cue {
	if len(rows) > 1<<16 {
		panic("danmaku: too many rows for cue indices")
	}
	cues := make([]Cue, 0, len(rows))
	ordered, byTime := true, true
	fixed := 0
	// Top and bottom commands often alternate, interspersed with rows
	// without commands. Keep two snapshots, never the caller's slice.
	type entry struct {
		cmd   [64]string
		n     int
		style Style
	}
	recent, older := &entry{}, &entry{}
	var previousMS int64
	base := ParseStyle(nil)
	for i := range rows {
		body, ms, commands := fields(&rows[i])
		if i > 0 && ms < previousMS {
			byTime = false
		}
		previousMS = ms
		body = commenttext.OverlayForList(body)
		if strings.TrimSpace(body) == "" {
			continue
		}
		var style Style
		switch {
		case len(commands) == 0:
			style = base
		case len(commands) > len(recent.cmd):
			// Bound storage only. Long lists are still parsed in full.
			style = ParseStyle(commands)
		case slices.Equal(commands, recent.cmd[:recent.n]):
			style = recent.style
		default:
			if !slices.Equal(commands, older.cmd[:older.n]) {
				older.n = copy(older.cmd[:], commands)
				older.style = ParseStyle(commands)
			}
			recent, older = older, recent
			style = recent.style
		}
		start, lifetime := ms, FixedLifetime
		if style.Position == Scroll {
			start -= ScrollLeadMS
			lifetime = ScrollLifetime
		} else {
			fixed++
		}
		if len(cues) > 0 && cues[len(cues)-1].Start > start {
			ordered = false
		}
		cues = append(cues, Cue{body, start, start + lifetime, style, uint16(i)})
	}
	if ordered {
		return cues
	}
	if byTime {
		return mergeEntrances(cues, fixed)
	}
	slices.SortStableFunc(cues, func(a, b Cue) int {
		return cmp.Compare(a.Start, b.Start)
	})
	return cues
}

// The input is in recorded time order. At each row, the earliest
// possible entrance of any following row is one scrolling lead earlier.
// Fixed captions up to and including that time can be emitted now:
// on ties they came first in the input. Only the rest must wait.
// The output never overtakes the input because each row is emitted once.
func mergeEntrances(cues []Cue, fixed int) []Cue {
	var slots [64]Cue
	pending, head := slots[:0], 0
	out := cues[:0]
	for _, cue := range cues {
		until := cue.Start
		if cue.Style.Position != Scroll {
			until -= ScrollLeadMS
		}
		first := head
		for head < len(pending) && pending[head].Start <= until {
			head++
		}
		if first != head {
			out = append(out, pending[first:head]...)
			fixed -= head - first
		}
		if cue.Style.Position == Scroll {
			out = append(out, cue)
			continue
		}
		if len(pending) == cap(pending) {
			// Reclaim space in batches. If the next second is too
			// dense, allocate once for the remaining fixed rows.
			dst := pending[:0]
			if head < len(slots)/4 {
				dst = make([]Cue, 0, fixed)
			}
			pending = append(dst, pending[head:]...)
			head = 0
		}
		pending = append(pending, cue)
	}
	return append(out, pending[head:]...)
}
