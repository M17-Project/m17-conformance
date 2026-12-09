package m17

// RandomizerSeq is the 46-byte (368-bit) pseudorandom sequence.
// Spec 2.2.0 Appendix §B "Randomizer Sequence", Table "Randomizer Values".
var RandomizerSeq = []byte{
	0xD6, 0xB5, 0xE2, 0x30, 0x82, 0xFF, 0x84, 0x62, 0xBA, 0x4E, 0x96, 0x90,
	0xD8, 0x98, 0xDD, 0x5D, 0x0C, 0xC8, 0x52, 0x43, 0x91, 0x1D, 0xF8, 0x6E,
	0x68, 0x2F, 0x35, 0xDA, 0x14, 0xEA, 0xCD, 0x76, 0x19, 0x8D, 0xD5, 0x80,
	0xD1, 0x33, 0x87, 0x13, 0x57, 0x18, 0x2D, 0x29, 0x78, 0xC3,
}

// Randomize XORs payload bits with the sequence, MSB of byte 0 first,
// restarting after byte 45. Applying it twice restores the input.
// Spec 2.2.0 §1.4.4 "Randomizer".
func Randomize(in []byte) []byte {
	seq := BytesToBits(RandomizerSeq)
	out := make([]byte, len(in))
	for i, b := range in {
		out[i] = b ^ seq[i%len(seq)]
	}
	return out
}

// Sync bursts. Spec 2.2.0 §2.4 "Synchronization Burst",
// Table "Frame Specific Sync Bursts".
const (
	SyncLSF    uint16 = 0x55F7
	SyncBERT   uint16 = 0xDF55
	SyncStream uint16 = 0xFF5D
	SyncPacket uint16 = 0x75FF
)

// EOTPattern repeats to form the End of Transmission marker.
// Spec 2.2.0 §1.4.5 "End of Transmission Marker".
const EOTPattern uint16 = 0x555D

// DibitToSymbol maps a dibit (MSB first) to a 4FSK symbol.
// Spec 2.2.0 §1.2, Table "Dibit Symbol Mapping to 4FSK Deviation".
func DibitToSymbol(msb, lsb byte) int {
	switch msb<<1 | lsb {
	case 0b01:
		return +3
	case 0b00:
		return +1
	case 0b10:
		return -1
	default:
		return -3
	}
}

// BitsToSymbols converts an even number of bits to symbols.
func BitsToSymbols(b []byte) []int {
	out := make([]int, len(b)/2)
	for i := range out {
		out[i] = DibitToSymbol(b[2*i], b[2*i+1])
	}
	return out
}

// SymbolToDibit is the inverse of DibitToSymbol.
func SymbolToDibit(s int) (msb, lsb byte) {
	switch s {
	case +3:
		return 0, 1
	case +1:
		return 0, 0
	case -1:
		return 1, 0
	default:
		return 1, 1
	}
}

// Preamble returns the 192-symbol preamble that precedes the given sync burst.
// LSF: alternating +3, -3. BERT: alternating -3, +3. The last preamble symbol
// is opposite the first sync symbol.
// Spec 2.2.0 §1.4.1 "Preamble" and §2.4.
func Preamble(sync uint16) []int {
	first := +3
	if sync == SyncBERT {
		first = -3
	}
	out := make([]int, 192)
	for i := range out {
		if i%2 == 0 {
			out[i] = first
		} else {
			out[i] = -first
		}
	}
	return out
}

// EOTBits returns the 384-bit End of Transmission marker.
func EOTBits() []byte {
	var out []byte
	for len(out) < 384 {
		out = append(out, UintToBits(uint64(EOTPattern), 16)...)
	}
	return out
}
