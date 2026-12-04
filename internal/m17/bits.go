// Package m17 is a clean-room implementation of the M17 RF layer, written
// only from the M17 specification pinned in spec/PIN (version 2.1.1). It exists
// to generate conformance vectors; it is not a general-purpose M17 library.
//
// Bit sequences are []byte slices holding one bit (0 or 1) per element, in
// transmission order. The spec sends the most significant bit first
// (spec 2.1.1 §2.3 "Modes", NOTE on big-endian order; §1.2 "Dibit, Symbol, and Frequency-shift").
package m17

import "fmt"

// SpecVersion is the version of the M17 specification this package follows.
const SpecVersion = "2.1.1"

// BytesToBits unpacks bytes into bits, most significant bit first.
func BytesToBits(b []byte) []byte {
	out := make([]byte, 0, len(b)*8)
	for _, v := range b {
		for i := 7; i >= 0; i-- {
			out = append(out, (v>>uint(i))&1)
		}
	}
	return out
}

// BitsToBytes packs bits into bytes, most significant bit first. A final
// partial byte is padded with zero bits on the right.
func BitsToBytes(bits []byte) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		if v > 1 {
			panic(fmt.Sprintf("bit %d has value %d", i, v))
		}
		out[i/8] |= v << uint(7-i%8)
	}
	return out
}

// UintToBits returns the low n bits of v, most significant bit first.
func UintToBits(v uint64, n int) []byte {
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = byte(v>>uint(n-1-i)) & 1
	}
	return out
}

// BitsToUint packs up to 64 bits, most significant bit first.
func BitsToUint(bits []byte) uint64 {
	var v uint64
	for _, b := range bits {
		v = v<<1 | uint64(b&1)
	}
	return v
}

// Concat joins bit slices into a new slice.
func Concat(parts ...[]byte) []byte {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Clone copies a bit slice.
func Clone(b []byte) []byte { return append([]byte(nil), b...) }
