package m17

// Puncture patterns. Spec 2.1.1 Appendix §E "Code Puncturing", linearized
// representations. A 1 keeps the bit, a 0 removes it. Patterns repeat over
// the encoded (Type 2) bits.

// P1 is used for the LSF (488 -> 368 bits). 61 entries: a leading 1 then the
// rate-2/3 matrix M = [1 0 1 1] repeated 15 times.
var P1 = func() []byte {
	p := []byte{1}
	for i := 0; i < 15; i++ {
		p = append(p, 1, 0, 1, 1)
	}
	return p
}()

// P2 is used for stream frame contents (296 -> 272 bits) and BERT frames.
var P2 = []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0}

// P3 is used for packet frames (420 -> 368 bits).
var P3 = []byte{1, 1, 1, 1, 1, 1, 1, 0}

// Puncture removes bits where the repeating pattern is 0.
func Puncture(type2, pattern []byte) []byte {
	out := make([]byte, 0, len(type2))
	for i, b := range type2 {
		if pattern[i%len(pattern)] == 1 {
			out = append(out, b)
		}
	}
	return out
}

// Depuncture reinserts Erased markers where Puncture removed bits, producing
// n Type 2 positions.
func Depuncture(type3, pattern []byte, n int) []byte {
	out := make([]byte, n)
	j := 0
	for i := 0; i < n; i++ {
		if pattern[i%len(pattern)] == 1 {
			out[i] = type3[j]
			j++
		} else {
			out[i] = Erased
		}
	}
	return out
}
