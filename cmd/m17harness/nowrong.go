package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/M17-Project/m17-conformance/internal/vector"
)

// judgeNoWrongData judges a vector whose decoder_expectation is
// "no_wrong_data": everything the decoder delivers must be right, and
// anything may be missing (FINDINGS.md F-021). For the outputs present:
//
//   - Expected lists of equal length (fns and payloads) are taken together
//     as items. The delivered items must appear among the expected ones in
//     the same order, with none repeated or invented: a subsequence.
//   - A boolean may be false, which claims nothing; true must be expected.
//   - Any other value must equal the expected value.
//
// Keys the vector does not expect are ignored, as elsewhere. The message
// says how much was delivered.
func judgeNoWrongData(v *vector.Vector, outputs map[string]any, r Result) Result {
	r.ExpectationNote = "no_wrong_data"
	var missing, partial []string
	done := map[string]bool{}

	// Parallel lists, grouped by length.
	groups := map[int][]string{}
	for _, k := range v.Stages {
		if l, ok := norm(v.Expected[k]).([]any); ok {
			groups[len(l)] = append(groups[len(l)], k)
		}
	}
	lens := make([]int, 0, len(groups))
	for n := range groups {
		lens = append(lens, n)
	}
	sort.Ints(lens)
	for _, n := range lens {
		keys := groups[n]
		for _, k := range keys {
			done[k] = true
		}
		var present []string
		var got [][]any
		for _, k := range keys {
			g, ok := outputs[k]
			if !ok {
				continue
			}
			l, ok := norm(g).([]any)
			if !ok {
				return wrong(r, k, -1, "expected a list", outputs)
			}
			present = append(present, k)
			got = append(got, l)
		}
		if len(present) == 0 {
			if n > 0 { // an expected empty list is met by delivering nothing
				missing = append(missing, keys...)
			}
			continue
		}
		m := len(got[0])
		for i, l := range got {
			if len(l) != m {
				return wrong(r, present[i], -1, fmt.Sprintf("%d items, but %s has %d", len(l), present[0], m), outputs)
			}
		}
		// Greedy subsequence match of delivered items against expected ones.
		j := 0
		for i := 0; i < m; i++ {
			for ; j < n; j++ {
				if itemEqual(v, present, got, i, j) {
					break
				}
			}
			if j == n {
				return wrong(r, strings.Join(present, "+"), i,
					fmt.Sprintf("item %d (%s) is not one of the transmitted items, in order", i, describeItem(present, got, i)), outputs)
			}
			j++
		}
		if m < n || len(present) < len(keys) {
			partial = append(partial, fmt.Sprintf("%s %d of %d", strings.Join(present, "+"), m, n))
		}
	}

	for _, k := range v.Stages {
		if done[k] {
			continue
		}
		want := norm(v.Expected[k])
		g, ok := outputs[k]
		if !ok {
			if want != false { // nothing delivered meets an expected false
				missing = append(missing, k)
			}
			continue
		}
		if wb, isBool := want.(bool); isBool {
			gb, ok := norm(g).(bool)
			switch {
			case !ok:
				return wrong(r, k, -1, "expected a boolean", outputs)
			case gb && !wb:
				return wrong(r, k, -1, "true, but the transmission does not have it", outputs)
			case !gb && wb:
				partial = append(partial, k+" false")
			}
			continue
		}
		if m := compare(k, want, g); m != nil {
			return wrong(r, k, m.Index, m.Detail, outputs)
		}
	}

	r.Status = Pass
	switch {
	case len(missing) == 0 && len(partial) == 0:
		r.Message = "no wrong data; complete"
	default:
		var parts []string
		if len(partial) > 0 {
			parts = append(parts, "partial: "+strings.Join(partial, ", "))
		}
		if len(missing) > 0 {
			parts = append(parts, "not delivered: "+strings.Join(missing, ", "))
		}
		r.Message = "no wrong data; " + strings.Join(parts, "; ")
	}
	return r
}

func itemEqual(v *vector.Vector, keys []string, got [][]any, i, j int) bool {
	for n, k := range keys {
		if compare(k, norm(v.Expected[k]).([]any)[j], got[n][i]) != nil {
			return false
		}
	}
	return true
}

func describeItem(keys []string, got [][]any, i int) string {
	var s []string
	for n, k := range keys {
		s = append(s, fmt.Sprintf("%s %v", k, got[n][i]))
	}
	return strings.Join(s, ", ")
}

func wrong(r Result, stage string, index int, detail string, outputs map[string]any) Result {
	r.Status = Fail
	r.FirstMismatch = &Mismatch{Stage: stage, Index: index, Detail: detail}
	r.Message = fmt.Sprintf("wrong data at %q: %s", stage, detail)
	r.Outputs = outputs
	return r
}
