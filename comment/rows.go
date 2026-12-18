package comment

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sh4869221b/niconico-mygo-shared/commenttext"
)

// Normalize returns the list text, or an empty string for a discarded row.
func Normalize(body string, ms int64) string {
	if ms < 0 || ms > 86_400_000 || strings.TrimSpace(body) == "" {
		return ""
	}
	return commenttext.List(body)
}

// Sort orders rows in place by timestamp, preserving ties. vpos must read
// the position from the row value without modifying it.
// Most responses consist of a few time-ordered threads. Merge them
// stably, and sort compact keys if the input is more disordered.
func Sort[T any](rows []T, vpos func(*T) int64) {
	// Only a retained, normalized response is guaranteed to fit the
	// compact keys. Keep application-owned lists safe outside those limits.
	fallback := func() {
		slices.SortStableFunc(rows, func(a, b T) int { return cmp.Compare(vpos(&a), vpos(&b)) })
	}
	if len(rows) > 1<<16 {
		fallback()
		return
	}
	type run struct{ lo, hi int }
	var runs [4]run
	used, start := 0, 0
	for i := 1; i < len(rows); i++ {
		if vpos(&rows[i-1]) <= vpos(&rows[i]) {
			continue
		}
		if used == len(runs)-1 {
			// More runs or arbitrary order: include the original index in
			// each key to break ties without moving rows during the sort.
			keys := make([]uint64, len(rows))
			for j := range rows {
				ms := uint64(vpos(&rows[j]))
				if ms >= 1<<48 {
					fallback()
					return
				}
				keys[j] = ms<<16 | uint64(j)
			}
			slices.Sort(keys)
			permuteCommentRows(rows, keys)
			return
		}
		runs[used] = run{start, i}
		used++
		start = i
	}
	if used == 0 {
		return
	}
	runs[used] = run{start, len(rows)}
	used++
	order := make([]uint16, len(rows))
	for i := range rows {
		// On a tie the earlier run wins, preserving response order.
		best := 0
		for j := 1; j < used; j++ {
			if vpos(&rows[runs[j].lo]) < vpos(&rows[runs[best].lo]) {
				best = j
			}
		}
		r := &runs[best]
		order[i] = uint16(r.lo)
		r.lo++
		if r.lo == r.hi {
			copy(runs[best:], runs[best+1:used])
			used--
		}
	}
	permuteCommentRows(rows, order)
}

// The low 16 bits of each key hold the source index. Apply the
// permutation in cycles, moving each pointer-rich row at most once.
func permuteCommentRows[T any, K uint64 | uint16](rows []T, order []K) {
	for start, key := range order {
		src := int(uint16(key))
		if src == start {
			continue
		}
		saved := rows[start]
		dst := start
		for src != start {
			rows[dst] = rows[src]
			order[dst] = K(dst) // mark the destination as filled
			dst = src
			src = int(uint16(order[dst]))
		}
		rows[dst] = saved
		order[dst] = K(dst)
	}
}
