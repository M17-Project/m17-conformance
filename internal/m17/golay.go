package m17

import "math/bits"

// Golay(24,12) extended code. Spec 2.1.1 Appendix §D "Golay Encoder".
//
// The encoder is built from the generator polynomial, not from the printed
// G matrix: the 11 check bits are the remainder of data(x)*x^11 divided by
// g(x), and a parity bit is appended. Tests check the result against the G
// matrix printed in the same appendix.

// golayPoly is g(x) = x^11 + x^10 + x^6 + x^5 + x^4 + x^2 + 1 (0xC75).
const golayPoly = 0xC75

// GolayEncode encodes 12 data bits (the low 12 bits of data) into a 24-bit
// codeword laid out as Appendix §D, Table "Golay Encoder Output":
// data in bits 23..12, check bits in 11..1, parity in bit 0.
//
// The spec does not say whether the parity bit gives even or odd overall
// parity. Even parity is the reading consistent with the printed G matrix
// (every row has weight 8); see FINDINGS.md.
func GolayEncode(data uint16) uint32 {
	d := uint32(data) & 0xFFF
	rem := d << 11
	for i := 22; i >= 11; i-- {
		if rem&(1<<uint(i)) != 0 {
			rem ^= golayPoly << uint(i-11)
		}
	}
	cw23 := d<<11 | rem&0x7FF
	parity := uint32(bits.OnesCount32(cw23) & 1)
	return cw23<<1 | parity
}

// golayErrTable maps r XOR GolayEncode(data(r)), which depends only on the
// error pattern e, back to e, for every e of weight 0 to 3.
var golayErrTable = func() map[uint32]uint32 {
	t := make(map[uint32]uint32, 2325)
	add := func(e uint32) {
		key := e ^ GolayEncode(uint16(e>>12))
		if _, dup := t[key]; dup {
			panic("golay: error table collision")
		}
		t[key] = e
	}
	add(0)
	for a := 0; a < 24; a++ {
		add(1 << uint(a))
		for b := a + 1; b < 24; b++ {
			add(1<<uint(a) | 1<<uint(b))
			for c := b + 1; c < 24; c++ {
				add(1<<uint(a) | 1<<uint(b) | 1<<uint(c))
			}
		}
	}
	return t
}()

// GolayDecode corrects up to 3 bit errors in a 24-bit codeword. It returns
// the 12 data bits, the number of corrected bits, and ok=false when the word
// is more than 3 bits from every codeword (bounded-distance decoding; the spec
// does not define decoder behaviour).
func GolayDecode(cw uint32) (data uint16, corrected int, ok bool) {
	cw &= 0xFFFFFF
	key := cw ^ GolayEncode(uint16(cw>>12))
	e, found := golayErrTable[key]
	if !found {
		return uint16(cw >> 12), 0, false
	}
	fixed := cw ^ e
	return uint16(fixed >> 12), bits.OnesCount32(e), true
}
