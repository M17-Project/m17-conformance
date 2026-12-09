package m17

// FrameBits is the payload size of every frame: 368 bits (spec 2.2.0 §2.1).
const FrameBits = 368

// QPP returns pi(x) = (45x + 92x^2) mod 368.
// Spec 2.2.0 Appendix §F "Interleaving".
func QPP(x int) int { return (45*x + 92*x*x) % FrameBits }

// Interleave moves the bit at input index i to output index pi(i), as in the
// appendix's "input index / output index" table.
func Interleave(in []byte) []byte {
	out := make([]byte, FrameBits)
	for i := 0; i < FrameBits; i++ {
		out[QPP(i)] = in[i]
	}
	return out
}

// Deinterleave reverses Interleave.
func Deinterleave(in []byte) []byte {
	out := make([]byte, FrameBits)
	for i := 0; i < FrameBits; i++ {
		out[i] = in[QPP(i)]
	}
	return out
}
