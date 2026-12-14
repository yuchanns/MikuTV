package tvui

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// virtualWindowIndices builds the sorted, deduplicated slice of item or row indices
// currently materialized for a virtualized strip or grid: the visible range [first, end)
// plus any off-screen focused index (and extraRadius neighbors) so ScrollIntoView can
// smoothly glide to it without destroying already-mounted visible siblings.
func virtualWindowIndices(first, end, extra, extraRadius, total int) []int {
	if total <= 0 {
		return nil
	}
	first = max(0, min(first, total))
	end = max(first, min(end, total))
	eFirst := max(0, extra-extraRadius)
	eEnd := min(total, extra+extraRadius+1)
	hasExtra := extra >= 0 && extra < total && (eFirst < first || eEnd > end)
	capHint := end - first
	if hasExtra {
		capHint += eEnd - eFirst
	}
	out := make([]int, 0, capHint)
	if hasExtra {
		if eEnd <= first {
			for i := eFirst; i < eEnd; i++ {
				out = append(out, i)
			}
			for i := first; i < end; i++ {
				out = append(out, i)
			}
			return out
		}
		if eFirst >= end {
			for i := first; i < end; i++ {
				out = append(out, i)
			}
			for i := eFirst; i < eEnd; i++ {
				out = append(out, i)
			}
			return out
		}
		// Overlapping ranges merge into a single contiguous span.
		lo := min(first, eFirst)
		hi := max(end, eEnd)
		for i := lo; i < hi; i++ {
			out = append(out, i)
		}
		return out
	}
	for i := first; i < end; i++ {
		out = append(out, i)
	}
	return out
}

// virtualWindowIndicesPinned returns [first, end) plus any out-of-range pinned indices
// in sorted, deduplicated order (used when first/last/current/focused rows must stay mounted).
func virtualWindowIndicesPinned(first, end int, pinned []int, total int) []int {
	if total <= 0 {
		return nil
	}
	first = max(0, min(first, total))
	end = max(first, min(end, total))
	out := make([]int, 0, (end-first)+len(pinned))
	for i := first; i < end; i++ {
		out = append(out, i)
	}
	for _, idx := range pinned {
		if idx < 0 || idx >= total || (idx >= first && idx < end) {
			continue
		}
		if !slices.Contains(out, idx) {
			out = append(out, idx)
		}
	}
	slices.Sort(out)
	return out
}

// virtualFor mounts only the materialized indices via MyGo 1.0's keyed ui.For reconciliation:
// moving focus inside the window does zero work, and sliding the window preserves every
// still-visible card or row (and its focus/zoom/ring animations) in place.
func virtualFor(indices func() []int, render func(int)) {
	memo := ui.NewMemoFunc(indices, slices.Equal[[]int])
	ui.For(memo, func(i int) int { return i }, render)
}
