package m17

import "errors"

// Type holds the LSF TYPE subfields.
// Spec 2.2.0 §3.1.2 "TYPE", Table "LSF TYPE Layout". As a 16-bit value,
// MSB first:
//
//	bits 15..12 reserved, 11 Signed Stream, 10..7 CAN,
//	6..5 Encryption Subtype, 4..3 Encryption Type, 2..1 Data Type,
//	0 Packet/Stream (1 = stream).
type Type struct {
	Stream     bool
	DataType   uint8 // 2 bits
	EncType    uint8 // 2 bits
	EncSubtype uint8 // 2 bits
	CAN        uint8 // 4 bits
	Signed     bool
	Reserved   uint8 // 4 bits; must be zero on transmit (§3.1.2)
}

// Pack returns the 16-bit TYPE value.
func (t Type) Pack() uint16 {
	v := uint16(t.Reserved&0xF) << 12
	if t.Signed {
		v |= 1 << 11
	}
	v |= uint16(t.CAN&0xF) << 7
	v |= uint16(t.EncSubtype&3) << 5
	v |= uint16(t.EncType&3) << 3
	v |= uint16(t.DataType&3) << 1
	if t.Stream {
		v |= 1
	}
	return v
}

// UnpackType splits a 16-bit TYPE value into its subfields.
func UnpackType(v uint16) Type {
	return Type{
		Stream:     v&1 == 1,
		DataType:   uint8(v>>1) & 3,
		EncType:    uint8(v>>3) & 3,
		EncSubtype: uint8(v>>5) & 3,
		CAN:        uint8(v>>7) & 0xF,
		Signed:     v>>11&1 == 1,
		Reserved:   uint8(v>>12) & 0xF,
	}
}

// LSD is the Link Setup Data: DST, SRC, TYPE, META (224 bits).
// Spec 2.2.0 §2.5.1 "Link Setup Data".
type LSD struct {
	Dst, Src uint64
	Type     uint16
	Meta     [14]byte
}

// Bytes returns the 28-byte LSD.
func (l LSD) Bytes() []byte {
	b := make([]byte, 0, 28)
	b = append(b, AddressBytes(l.Dst)...)
	b = append(b, AddressBytes(l.Src)...)
	b = append(b, byte(l.Type>>8), byte(l.Type))
	b = append(b, l.Meta[:]...)
	return b
}

// LSFBytes returns the 30-byte LSF: the LSD followed by its CRC, big-endian.
// Spec 2.2.0 §2.5.2 "Link Setup Frame", §2.6 "CRC".
func (l LSD) LSFBytes() []byte {
	b := l.Bytes()
	c := CRC16(b)
	return append(b, byte(c>>8), byte(c))
}

// ParseLSF splits a 30-byte LSF and reports whether its CRC is valid.
func ParseLSF(b []byte) (l LSD, crc uint16, crcOK bool) {
	var a, s uint64
	for i := 0; i < 6; i++ {
		a = a<<8 | uint64(b[i])
		s = s<<8 | uint64(b[6+i])
	}
	l.Dst, l.Src = a, s
	l.Type = uint16(b[12])<<8 | uint16(b[13])
	copy(l.Meta[:], b[14:28])
	crc = uint16(b[28])<<8 | uint16(b[29])
	return l, crc, CRC16(b[:28]) == crc
}

// Stages records every intermediate bit sequence of a frame encoding, so a
// failing implementation can see where it diverges.
type Stages struct {
	Type1       []byte // contents bits fed to FEC
	Type2       []byte // after convolutional coding (includes flush bits)
	Type3       []byte // after puncturing
	LICH        []byte // stream frames only: 48 LICH bits
	LICHEncoded []byte // stream frames only: 96 Golay-coded LICH bits
	Combined    []byte // stream frames only: LICH(96) + Type3(272)
	Type4       []byte // after interleaving
	Randomized  []byte // after randomizing
	Frame       []byte // sync burst + randomized payload, 384 bits
}

func finish(s *Stages, preInterleave []byte, sync uint16) {
	s.Type4 = Interleave(preInterleave)
	s.Randomized = Randomize(s.Type4)
	s.Frame = Concat(UintToBits(uint64(sync), 16), s.Randomized)
}

// EncodeLSF runs the LSF through FEC and the physical layer.
// Spec 2.2.0 §2.7 "LSF Contents ECC/FEC": 240 Type 1 bits + 4 flush bits,
// rate 1/2 -> 488 Type 2, P1 -> 368 Type 3, interleave -> Type 4, randomize,
// prepend LSF sync burst.
func EncodeLSF(lsf []byte) Stages {
	var s Stages
	s.Type1 = BytesToBits(lsf)
	s.Type2 = ConvEncode(s.Type1)
	s.Type3 = Puncture(s.Type2, P1)
	finish(&s, s.Type3, SyncLSF)
	return s
}

// LICH builds the 48-bit Link Information Channel for chunk cnt (0..5):
// LSF bytes 5*cnt .. 5*cnt+4, then LICH_CNT in the top 3 bits of byte 5 with
// the 5 reserved bits zero. Spec 2.2.0 §2.8.1, "Link Information Channel".
func LICH(lsf []byte, cnt int) []byte {
	b := append(Clone(lsf[5*cnt:5*cnt+5]), byte(cnt)<<5)
	return BytesToBits(b)
}

// GolayEncodeBits encodes a bit sequence 12 bits at a time, first 12 bits
// first (spec 2.2.0 §2.8.1 "LICH Contents ECC/FEC").
func GolayEncodeBits(in []byte) []byte {
	var out []byte
	for i := 0; i+12 <= len(in); i += 12 {
		cw := GolayEncode(uint16(BitsToUint(in[i : i+12])))
		out = append(out, UintToBits(uint64(cw), 24)...)
	}
	return out
}

// StreamContents returns the 144 Type 1 bits: FN (16) then STREAM (128).
// Spec 2.2.0 §2.8.1 "Stream Contents".
func StreamContents(fn uint16, payload []byte) []byte {
	return Concat(UintToBits(uint64(fn), 16), BytesToBits(payload))
}

// EncodeStreamFrame builds a stream frame from the LSF, LICH counter, frame
// number and 16-byte payload. Spec 2.2.0 §2.8.1: LICH -> 4x Golay(24,12) ->
// 96 bits; contents + 4 flush -> 296 Type 2 -> P2 -> 272 Type 3; combine
// LICH then contents; interleave; randomize; prepend stream sync burst.
func EncodeStreamFrame(lsf []byte, lichCnt int, fn uint16, payload []byte) Stages {
	var s Stages
	s.LICH = LICH(lsf, lichCnt)
	s.LICHEncoded = GolayEncodeBits(s.LICH)
	s.Type1 = StreamContents(fn, payload)
	s.Type2 = ConvEncode(s.Type1)
	s.Type3 = Puncture(s.Type2, P2)
	s.Combined = Concat(s.LICHEncoded, s.Type3)
	finish(&s, s.Combined, SyncStream)
	return s
}

// ErrSync is returned when a frame does not start with the expected sync burst.
var ErrSync = errors.New("sync burst mismatch")

// DecodedLSF is the result of decoding an LSF frame.
type DecodedLSF struct {
	Stages
	LSF       []byte
	CRCOK     bool
	Distance  int
	SyncValid bool
}

// DecodeLSF reverses EncodeLSF on a 384-bit frame (hard decision).
func DecodeLSF(frame []byte) DecodedLSF {
	var d DecodedLSF
	d.SyncValid = BitsToUint(frame[:16]) == uint64(SyncLSF)
	d.Frame = frame
	d.Randomized = frame[16:]
	d.Type4 = Randomize(d.Randomized)
	d.Type3 = Deinterleave(d.Type4)
	t2 := Depuncture(d.Type3, P1, 488)
	d.Type1, d.Distance = ViterbiDecode(t2)
	d.LSF = BitsToBytes(d.Type1)
	_, _, d.CRCOK = ParseLSF(d.LSF)
	return d
}

// DecodedStream is the result of decoding a stream frame.
type DecodedStream struct {
	Stages
	LICHCnt      int
	LICHChunk    []byte // 5 bytes
	LICHOK       bool   // all four Golay words decoded
	FN           uint16
	Payload      []byte
	Distance     int
	GolayCorrect int
	SyncValid    bool
}

// DecodeStreamFrame reverses EncodeStreamFrame on a 384-bit frame.
func DecodeStreamFrame(frame []byte) DecodedStream {
	var d DecodedStream
	d.SyncValid = BitsToUint(frame[:16]) == uint64(SyncStream)
	d.Frame = frame
	d.Randomized = frame[16:]
	d.Type4 = Randomize(d.Randomized)
	d.Combined = Deinterleave(d.Type4)
	d.LICHEncoded = d.Combined[:96]
	d.Type3 = d.Combined[96:]
	d.LICHOK = true
	var lich []byte
	for i := 0; i < 4; i++ {
		data, n, ok := GolayDecode(uint32(BitsToUint(d.LICHEncoded[24*i : 24*i+24])))
		d.LICHOK = d.LICHOK && ok
		d.GolayCorrect += n
		lich = append(lich, UintToBits(uint64(data), 12)...)
	}
	d.LICH = lich
	lb := BitsToBytes(lich)
	d.LICHChunk = lb[:5]
	d.LICHCnt = int(lb[5] >> 5)
	t2 := Depuncture(d.Type3, P2, 296)
	d.Type1, d.Distance = ViterbiDecode(t2)
	d.FN = uint16(BitsToUint(d.Type1[:16]))
	d.Payload = BitsToBytes(d.Type1[16:])
	return d
}
