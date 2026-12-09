package m17

// PRBS9 is the M17 BERT pseudorandom generator. Spec 2.2.0 Appendix §G.1
// "PRBS Generation": polynomial x^9 + x^5 + 1; figure "M17 LFSR": cells 1..9,
// the new bit is cell 5 XOR cell 9, it is shifted into cell 1 and is also the
// output bit.
//
// State holds cell 1 in bit 0 through cell 9 in bit 8. §G.1: "The PRBS9
// SHOULD be initialized with cell 1 set to 1 and cells 2--9 set to 0. The
// first 32 output bits are then ... (0x08C272AC)." (FINDINGS F-013.)
type PRBS9 struct {
	State uint16
}

// NewPRBS9 returns a generator in the spec's recommended initial state.
func NewPRBS9() *PRBS9 { return &PRBS9{State: 1} }

// Next returns the next output bit.
func (p *PRBS9) Next() byte {
	fb := byte(p.State>>4&1) ^ byte(p.State>>8&1) // cell 5 XOR cell 9
	p.State = (p.State<<1 | uint16(fb)) & 0x1FF
	return fb
}

// Bits returns the next n output bits.
func (p *PRBS9) Bits(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = p.Next()
	}
	return out
}

// BERTBits is the number of PRBS9 bits in one BERT frame. Spec 2.2.0
// §2.10.1 "BERT Contents".
const BERTBits = 197

// EncodeBERTFrame runs 197 Type 1 bits through FEC and the physical layer.
// Spec 2.2.0 §2.10.1 "BERT Contents ECC/FEC": 197 + 4 flush bits, rate 1/2
// -> 402 Type 2, P2 -> 369 bits of which the last is discarded -> 368 Type 3,
// interleave, randomize, prepend the BERT sync burst.
func EncodeBERTFrame(type1 []byte) Stages {
	var s Stages
	s.Type1 = Clone(type1)
	s.Type2 = ConvEncode(s.Type1)
	p := Puncture(s.Type2, P2)
	if len(p) != 369 {
		panic("BERT puncturing did not give 369 bits")
	}
	s.Type3 = p[:368]
	finish(&s, s.Type3, SyncBERT)
	return s
}

// DecodedBERTFrame is the result of decoding one BERT frame.
type DecodedBERTFrame struct {
	Stages
	Distance  int
	SyncValid bool
}

// DecodeBERTFrame reverses EncodeBERTFrame. The discarded 369th bit is
// treated as an erasure.
func DecodeBERTFrame(frame []byte) DecodedBERTFrame {
	var d DecodedBERTFrame
	d.SyncValid = BitsToUint(frame[:16]) == uint64(SyncBERT)
	d.Frame = frame
	d.Randomized = frame[16:]
	d.Type4 = Randomize(d.Randomized)
	d.Type3 = Deinterleave(d.Type4)
	t2 := Depuncture(append(Clone(d.Type3), Erased), P2, 402)
	d.Type1, d.Distance = ViterbiDecode(t2)
	return d
}

// BERTResult is what a BERT receiver reports.
type BERTResult struct {
	Synced      bool
	SyncBit     int // index of the last of the 18 good bits that gave sync, or -1
	BitsCounted int
	Errors      int
	Resyncs     int
}

// BERTWindow and BERTResyncErrors: the sliding window and the error count
// that restarts synchronization. Spec 2.2.0 Appendix §G.2.3.
const (
	BERTWindow       = 128
	BERTResyncErrors = 25
)

// BERTReceive runs the receiver of spec 2.2.0 Appendix §G.2 over a stream of
// received PRBS bits.
//
//   - §G.2.1 Synchronization: each received bit is XORed with the LFSR taps
//     (cells 5 and 9); a 1 is an error and resets the count of good bits; the
//     received bit is then shifted into the LFSR. 18 consecutive good bits
//     synchronize.
//   - §G.2.2 Counting: after sync, each received bit is compared with a
//     free-running generator continuing from the synchronized state.
//   - §G.2.3 Resynchronization: "The receiver shall count the bit errors
//     among the last 128 bits compared since synchronization (a sliding
//     window, updated with each bit). When this count reaches 25, the
//     synchronization process starts anew." (FINDINGS F-014.)
//
// Bits and errors during synchronization are not counted.
func BERTReceive(rx []byte) BERTResult {
	r := BERTResult{SyncBit: -1}
	var st uint16
	good := 0
	synced := false
	var gen PRBS9
	var window [BERTWindow]byte // errors among the last BERTWindow bits compared
	compared, windowErr := 0, 0
	for i, b := range rx {
		if !synced {
			fb := byte(st>>4&1) ^ byte(st>>8&1)
			if fb^b == 1 {
				good = 0
			} else {
				good++
			}
			st = (st<<1 | uint16(b)) & 0x1FF
			if good == 18 {
				synced = true
				r.Synced = true
				if r.SyncBit < 0 {
					r.SyncBit = i
				}
				gen.State = st
				window, compared, windowErr = [BERTWindow]byte{}, 0, 0
			}
			continue
		}
		r.BitsCounted++
		var e byte
		if gen.Next() != b {
			e = 1
			r.Errors++
		}
		slot := compared % BERTWindow
		windowErr += int(e) - int(window[slot]) // the bit leaving the window
		window[slot] = e
		compared++
		if windowErr >= BERTResyncErrors {
			synced = false
			good = 0
			r.Resyncs++
		}
	}
	return r
}
