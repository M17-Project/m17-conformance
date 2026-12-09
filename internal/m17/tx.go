package m17

import "fmt"

// Transmissions. Spec 2.2.0 §1.4 "Transmission": a preamble, then one or more
// sync bursts each followed by a payload, then the EoT marker. Every frame
// (sync burst + payload) is 384 bits, 192 symbols; so are the preamble and
// the EoT marker.

// FrameSymbols is the length of a frame, the preamble and the EoT, in symbols.
const FrameSymbols = 192

// StreamTransmission builds the symbols of a Stream Mode transmission:
// preamble, LSF, one stream frame per payload, EoT. Spec 2.2.0 §2.8
// "Stream Mode" and §2.8.1: FN counts from 0 and the last frame has the
// end-of-stream bit (bit 15) set; LICH_CNT starts at 0 and counts modulo 6.
// firstFN lets a transmission start at another frame number; the LICH
// counter still starts at 0.
func StreamTransmission(lsf []byte, payloads [][]byte, firstFN uint16) []int {
	out := Preamble(SyncLSF)
	out = append(out, BitsToSymbols(EncodeLSF(lsf).Frame)...)
	out = append(out, StreamFramesSymbols(lsf, payloads, firstFN, 0, true)...)
	return append(out, BitsToSymbols(EOTBits())...)
}

// StreamFramesSymbols encodes consecutive stream frames: frame i has FN
// (firstFN + i) mod 0x8000 and LICH_CNT (firstCnt + i) mod 6. If last, the
// final frame has the end-of-stream bit set.
func StreamFramesSymbols(lsf []byte, payloads [][]byte, firstFN uint16, firstCnt int, last bool) []int {
	var out []int
	for i, p := range payloads {
		fn := (firstFN + uint16(i)) & 0x7FFF
		if last && i == len(payloads)-1 {
			fn |= 0x8000
		}
		out = append(out, BitsToSymbols(EncodeStreamFrame(lsf, (firstCnt+i)%6, fn, p).Frame)...)
	}
	return out
}

// PacketTransmission builds a Packet Mode transmission: preamble, LSF, the
// packet frames, EoT. Spec 2.2.0 §2.9 "Packet Mode".
func PacketTransmission(lsf, data []byte) ([]int, error) {
	frames, err := PacketContents(data)
	if err != nil {
		return nil, err
	}
	out := Preamble(SyncLSF)
	out = append(out, BitsToSymbols(EncodeLSF(lsf).Frame)...)
	for _, f := range frames {
		out = append(out, BitsToSymbols(EncodePacketFrame(f).Frame)...)
	}
	return append(out, BitsToSymbols(EOTBits())...), nil
}

// BERTTransmission builds a BERT Mode transmission: the BERT preamble,
// n BERT frames from a PRBS9 in its initial state, EoT. Spec 2.2.0 §2.10
// "BERT Mode" (no LSF) and §2.10.1 (the generator is not reset between
// frames).
func BERTTransmission(n int) []int {
	out := Preamble(SyncBERT)
	g := NewPRBS9()
	for i := 0; i < n; i++ {
		out = append(out, BitsToSymbols(EncodeBERTFrame(g.Bits(BERTBits)).Frame)...)
	}
	return append(out, BitsToSymbols(EOTBits())...)
}

// RxResult is what DecodeTransmission recovers.
type RxResult struct {
	Preamble bool
	EOT      bool

	LSF      []byte // from the LSF frame, or reassembled from LICH
	LSFCRCOK bool
	// LSFFromLICH is set when no LSF frame was received and the LSF was
	// rebuilt from LICH chunks; LSFCompleteFrame is then the index (from 0,
	// among stream frames received) of the frame that completed it.
	LSFFromLICH      bool
	LSFCompleteFrame int

	FNs      []uint16
	Payloads [][]byte
	EOS      bool // a stream frame with the end-of-stream bit was received

	PacketFrames   []DecodedPacketFrame
	PacketData     []byte
	PacketComplete bool
	PacketCRCOK    bool

	BERT [][]byte // Type 1 bits of each BERT frame
}

func isPreamble(s []int) bool {
	for i := 1; i < len(s); i++ {
		if (s[i] != 3 && s[i] != -3) || s[i] != -s[i-1] {
			return false
		}
	}
	return s[0] == 3 || s[0] == -3
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SymbolsToBits converts symbols to bits (inverse of BitsToSymbols).
func SymbolsToBits(s []int) []byte {
	out := make([]byte, 0, 2*len(s))
	for _, v := range s {
		m, l := SymbolToDibit(v)
		out = append(out, m, l)
	}
	return out
}

// DecodeTransmission decodes a symbol stream made of whole 192-symbol blocks
// (preamble, frames, EoT), as the generator builds them. It identifies each
// frame by its sync burst. It is the generator's reference receiver for
// Layers 3 and 4; it is not a model of symbol timing or sync search.
func DecodeTransmission(sym []int) (RxResult, error) {
	var r RxResult
	if len(sym)%FrameSymbols != 0 {
		return r, fmt.Errorf("%d symbols is not a whole number of frames", len(sym))
	}
	eot := BitsToSymbols(EOTBits())
	var lich [6][]byte
	have := 0
	streamFrames := 0
	for off := 0; off < len(sym); off += FrameSymbols {
		blk := sym[off : off+FrameSymbols]
		switch {
		case off == 0 && isPreamble(blk):
			r.Preamble = true
			continue
		case equalInts(blk, eot):
			r.EOT = true
			continue
		}
		bits := SymbolsToBits(blk)
		switch uint16(BitsToUint(bits[:16])) {
		case SyncLSF:
			d := DecodeLSF(bits)
			r.LSF, r.LSFCRCOK = d.LSF, d.CRCOK
		case SyncStream:
			d := DecodeStreamFrame(bits)
			r.FNs = append(r.FNs, d.FN)
			r.Payloads = append(r.Payloads, d.Payload)
			if d.FN&0x8000 != 0 {
				r.EOS = true
			}
			if r.LSF == nil && d.LICHOK && d.LICHCnt < 6 {
				if lich[d.LICHCnt] == nil {
					have++
				}
				lich[d.LICHCnt] = d.LICHChunk
				if have == 6 {
					var l []byte
					for _, c := range lich {
						l = append(l, c...)
					}
					if _, _, ok := ParseLSF(l); ok {
						r.LSF, r.LSFCRCOK = l, true
						r.LSFFromLICH = true
						r.LSFCompleteFrame = streamFrames
					}
				}
			}
			streamFrames++
		case SyncPacket:
			r.PacketFrames = append(r.PacketFrames, DecodePacketFrame(bits))
		case SyncBERT:
			r.BERT = append(r.BERT, DecodeBERTFrame(bits).Type1)
		default:
			return r, fmt.Errorf("block at symbol %d has no known sync burst", off)
		}
	}
	if len(r.PacketFrames) > 0 {
		data, ok, err := ReassemblePacket(r.PacketFrames)
		r.PacketComplete = err == nil
		r.PacketData, r.PacketCRCOK = data, ok
	}
	return r, nil
}
