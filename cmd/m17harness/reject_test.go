package main

import (
	"testing"

	"github.com/M17-Project/m17-conformance/internal/vector"
)

// A vector expecting rejection passes on any "rejected" reason and fails
// when the adapter returns a result instead.
func TestJudgeRejected(t *testing.T) {
	v := &vector.Vector{
		ID: "callsign/encode/reject-x", Mode: "encode", Op: "callsign_encode",
		Expected: map[string]any{"rejected": true},
		Stages:   []string{"rejected"}, Required: []string{"rejected"},
	}
	cases := []struct {
		out  map[string]any
		want string
	}{
		{map[string]any{"rejected": "character not in the alphabet"}, Pass},
		{map[string]any{"rejected": true}, Pass},
		{map[string]any{"rejected": ""}, Fail},
		{map[string]any{"address": map[string]any{"hex": "000000000000", "bits": 48}}, Fail},
	}
	for i, c := range cases {
		if got := judge(v, c.out, Result{}); got.Status != c.want {
			t.Errorf("case %d: %v, want %v (%s)", i, got.Status, c.want, got.Message)
		}
	}
}
