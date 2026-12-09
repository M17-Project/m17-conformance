package m17

// Convolutional code, rate 1/2, constraint length K=5.
// Spec 2.2.0 Appendix §C "Convolutional Encoder":
//
//	G1(D) = 1 + D^3 + D^4
//	G2(D) = 1 + D + D^2 + D^4
//
// "The output from the encoder must be read alternately": G1 then G2 for each
// input bit. §C: "the encoder's shift register shall hold all zeros before
// the first bit, and the 4 tail bits (called flush bits in the Data Link
// Layer) shall be zero" (FINDINGS F-002).

// FlushBits is the number of tail bits appended before encoding
// (§2.7, §2.8.1, Appendix §C).
const FlushBits = 4

// ConvEncode appends 4 zero flush bits to in and encodes the result,
// returning 2*(len(in)+4) bits.
func ConvEncode(in []byte) []byte {
	src := Concat(in, make([]byte, FlushBits))
	out := make([]byte, 0, 2*len(src))
	var d1, d2, d3, d4 byte // D^1..D^4: previous inputs, zero at start
	for _, u := range src {
		g1 := u ^ d3 ^ d4
		g2 := u ^ d1 ^ d2 ^ d4
		out = append(out, g1, g2)
		d4, d3, d2, d1 = d3, d2, d1, u
	}
	return out
}

// convStep returns the two output bits for input u from state s, and the next
// state. The state holds the last four inputs, most recent in bit 0.
func convStep(s int, u byte) (g1, g2 byte, next int) {
	d1 := byte(s & 1)
	d2 := byte(s>>1) & 1
	d3 := byte(s>>2) & 1
	d4 := byte(s>>3) & 1
	g1 = u ^ d3 ^ d4
	g2 = u ^ d1 ^ d2 ^ d4
	next = (s<<1 | int(u)) & 0xF
	return
}

// Erased marks a depunctured position that carries no information.
const Erased = 2

// ViterbiDecode is a hard-decision maximum-likelihood decoder for the code
// above. type2 holds 0, 1 or Erased per encoded bit (use Depuncture to build
// it). It returns len(type2)/2 - 4 information bits, with the flush bits
// removed, and the Hamming distance between the input and the re-encoded
// path (the number of bits the decoder changed).
//
// The decoder starts in state 0 and ends in state 0 (zero start state and
// zero flush bits, spec 2.2.0 Appendix §C). Ties are broken toward the lower
// predecessor state, so results are deterministic. Vectors only require an
// exact output when ViterbiClosestPaths shows the closest path is unique.
func ViterbiDecode(type2 []byte) (info []byte, distance int) {
	info, distance, _ = viterbi(type2, false)
	return
}

// ViterbiClosestPaths returns the number of code paths (start and end in
// state 0) at the minimum Hamming distance from type2, ignoring Erased
// positions. When it is 1, every maximum-likelihood hard-decision decoder
// that knows the start and end states must return the same bits; when it is
// larger, the result depends on tie-breaking. Counts saturate at 1<<30.
func ViterbiClosestPaths(type2 []byte) int {
	_, _, n := viterbi(type2, false)
	return n
}

// ViterbiDecodeAltTies is ViterbiDecode with ties broken toward the higher
// predecessor state. The generator uses it to confirm that an expected
// correction does not depend on tie-breaking.
func ViterbiDecodeAltTies(type2 []byte) (info []byte, distance int) {
	info, distance, _ = viterbi(type2, true)
	return
}

func viterbi(type2 []byte, preferHigh bool) (info []byte, distance, closest int) {
	steps := len(type2) / 2
	const inf = 1 << 30
	metric := make([]int, 16)
	count := make([]int, 16) // number of paths reaching each state at its metric
	for i := 1; i < 16; i++ {
		metric[i] = inf
	}
	count[0] = 1
	prev := make([][16]int8, steps)
	bitIn := make([][16]byte, steps)
	for t := 0; t < steps; t++ {
		r1, r2 := type2[2*t], type2[2*t+1]
		next := []int{inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf, inf}
		nextCount := make([]int, 16)
		for s := 0; s < 16; s++ {
			if metric[s] >= inf {
				continue
			}
			for u := byte(0); u < 2; u++ {
				g1, g2, ns := convStep(s, u)
				m := metric[s]
				if r1 != Erased && r1 != g1 {
					m++
				}
				if r2 != Erased && r2 != g2 {
					m++
				}
				switch {
				case m < next[ns]:
					nextCount[ns] = count[s]
				case m == next[ns]:
					nextCount[ns] = min(nextCount[ns]+count[s], inf)
				}
				if m < next[ns] || (preferHigh && m == next[ns]) {
					next[ns] = m
					prev[t][ns] = int8(s)
					bitIn[t][ns] = u
				}
			}
		}
		metric, count = next, nextCount
	}
	// Flush bits are zero, so the path ends in state 0.
	s := 0
	distance = metric[0]
	all := make([]byte, steps)
	for t := steps - 1; t >= 0; t-- {
		all[t] = bitIn[t][s]
		s = int(prev[t][s])
	}
	return all[:steps-FlushBits], distance, count[0]
}
