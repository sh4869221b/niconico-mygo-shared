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
// list text, recorded milliseconds and commands. The two apps retain at
// most 15,000 rows. Larger inputs must still fit the uint16 row index.
func Cues[T any](rows []T, fields func(*T) (string, int64, []string)) []Cue {
	if len(rows) > 1<<16 {
		panic("danmaku: too many rows for cue indices")
	}
	cues := make([]Cue, 0, len(rows))
	ordered, byTime := true, true
	fixed := 0
	var previous []string
	var previousMS int64
	style := ParseStyle(nil)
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
		if !slices.Equal(commands, previous) {
			style = ParseStyle(commands)
			previous = commands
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
		// Each kind has a constant time offset. Merge the two ordered
		// streams, delaying fixed cues until the moving ones catch up.
		// At equal starts the fixed cue came first in the original list.
		pending := make([]Cue, 0, fixed)
		out := cues[:0]
		for _, cue := range cues {
			if cue.Style.Position != Scroll {
				pending = append(pending, cue)
				continue
			}
			for len(pending) > 0 && pending[0].Start <= cue.Start {
				out = append(out, pending[0])
				pending = pending[1:]
			}
			out = append(out, cue)
		}
		return append(out, pending...)
	}
	slices.SortStableFunc(cues, func(a, b Cue) int {
		return cmp.Compare(a.Start, b.Start)
	})
	return cues
}
