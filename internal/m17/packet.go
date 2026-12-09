package m17

import (
	"errors"
	"fmt"
)

// Packet Mode limits. Spec 2.2.0 §2.9 "Packet Mode": up to 823 bytes of
// Application Packet Data plus a 2-byte CRC, 25 to 825 (33 x 25) bytes in
// 1 to 33 Packet Frames.
const (
	MaxPacketData   = 823
	PacketChunk     = 25
	MaxPacketFrames = 33
)

// EncodeDataTypeSpecifier encodes a packet data type specifier "using the
// same format as UTF-8": 0..2^21-1 in 1 to 4 bytes, values 0..127 as
// themselves. Spec 2.2.0 §3.3.2 "Packet Data": "The UTF-8 bit layout applies
// to every value from 0 to 2^21-1, including values that UTF-8 itself
// excludes (0xD800 to 0xDFFF and above 0x10FFFF). The shortest form shall be
// used" (FINDINGS F-015).
func EncodeDataTypeSpecifier(v uint32) ([]byte, error) {
	switch {
	case v < 1<<7:
		return []byte{byte(v)}, nil
	case v < 1<<11:
		return []byte{0xC0 | byte(v>>6), 0x80 | byte(v&0x3F)}, nil
	case v < 1<<16:
		return []byte{0xE0 | byte(v>>12), 0x80 | byte(v>>6&0x3F), 0x80 | byte(v&0x3F)}, nil
	case v < 1<<21:
		return []byte{0xF0 | byte(v>>18), 0x80 | byte(v>>12&0x3F), 0x80 | byte(v>>6&0x3F), 0x80 | byte(v&0x3F)}, nil
	}
	return nil, fmt.Errorf("data type specifier %d is not below 2^21", v)
}

// Errors from DecodeDataTypeSpecifier.
var (
	ErrSpecifierEmpty     = errors.New("no data type specifier")
	ErrSpecifierLead      = errors.New("not a valid first byte of a data type specifier")
	ErrSpecifierTruncated = errors.New("data type specifier is cut short")
	ErrSpecifierCont      = errors.New("expected a continuation byte (10xxxxxx)")
	ErrSpecifierOverlong  = errors.New("overlong data type specifier")
)

// DecodeDataTypeSpecifier reads the data type specifier at the start of b
// and returns its value and length in bytes. Spec 2.2.0 §3.3.2: "a receiver
// shall treat a longer (overlong) form, or any other byte sequence that does
// not follow this layout (for example, a missing or unexpected continuation
// byte), as invalid." The layout is UTF-8's: a first byte 0xxxxxxx,
// 110xxxxx, 1110xxxx or 11110xxx, then 0 to 3 bytes 10xxxxxx.
func DecodeDataTypeSpecifier(b []byte) (v uint32, n int, err error) {
	if len(b) == 0 {
		return 0, 0, ErrSpecifierEmpty
	}
	var min uint32
	switch c := b[0]; {
	case c < 0x80:
		return uint32(c), 1, nil
	case c&0xE0 == 0xC0:
		n, v, min = 2, uint32(c&0x1F), 1<<7
	case c&0xF0 == 0xE0:
		n, v, min = 3, uint32(c&0x0F), 1<<11
	case c&0xF8 == 0xF0:
		n, v, min = 4, uint32(c&0x07), 1<<16
	default: // a continuation byte, or 11111xxx
		return 0, 0, ErrSpecifierLead
	}
	if len(b) < n {
		return 0, 0, ErrSpecifierTruncated
	}
	for _, c := range b[1:n] {
		if c&0xC0 != 0x80 {
			return 0, 0, ErrSpecifierCont
		}
		v = v<<6 | uint32(c&0x3F)
	}
	if v < min {
		return 0, 0, ErrSpecifierOverlong
	}
	return v, n, nil
}

// Packet protocol identifiers. Spec 2.2.0 §3.3.2, Table "Reserved Packet
// Protocol Identifiers".
const (
	ProtocolRAW     = 0x00
	ProtocolAX25    = 0x01
	ProtocolAPRS    = 0x02
	Protocol6LoWPAN = 0x03
	ProtocolIPv4    = 0x04
	ProtocolSMS     = 0x05
	ProtocolWinlink = 0x06
)

// SMSPacketData returns the Application Packet Data for an SMS: the data type
// specifier 0x05, the UTF-8 text, and a terminating null byte. Spec 2.2.0
// §3.3.2 (SMS: "null-terminated, UTF-8 encoded string") and §2.9.1 (the CRC
// covers "the terminating null-byte in the case of text").
func SMSPacketData(text string) ([]byte, error) {
	d := append([]byte{ProtocolSMS}, text...)
	d = append(d, 0)
	if len(d) > MaxPacketData {
		return nil, fmt.Errorf("SMS packet data is %d bytes, more than %d", len(d), MaxPacketData)
	}
	return d, nil
}

// SinglePacket appends the CRC (big-endian) to the Application Packet Data.
// Spec 2.2.0 §2.9 Table "Single Packet", §2.6 "CRC".
func SinglePacket(data []byte) []byte {
	c := CRC16(data)
	return append(Clone(data), byte(c>>8), byte(c))
}

// PacketMetadata returns the 6-bit packet metadata: the EOF bit then the
// 5-bit Packet Frame/Byte Counter. Spec 2.2.0 §2.9.1, Table "Packet Layout"
// (byte 25, bits 7..2).
func PacketMetadata(eof bool, counter int) []byte {
	v := uint64(counter & 0x1F)
	if eof {
		v |= 1 << 5
	}
	return UintToBits(v, 6)
}

// PacketContents splits the Application Packet Data into the 206-bit Type 1
// contents of each Packet Frame. Spec 2.2.0 §2.9.1 "Packet Contents": the
// data with its CRC is cut into 25-byte chunks; the last chunk is padded with
// null bytes; every frame but the last carries EOF = 0 and the frame counter
// (from 0); the last carries EOF = 1 and its number of valid bytes (1..25).
func PacketContents(data []byte) ([][]byte, error) {
	if len(data) > MaxPacketData {
		return nil, fmt.Errorf("packet data is %d bytes, more than %d", len(data), MaxPacketData)
	}
	sp := SinglePacket(data)
	var frames [][]byte
	for i := 0; i < len(sp); i += PacketChunk {
		chunk := make([]byte, PacketChunk)
		n := copy(chunk, sp[i:])
		last := i+PacketChunk >= len(sp)
		var meta []byte
		if last {
			meta = PacketMetadata(true, n)
		} else {
			meta = PacketMetadata(false, len(frames))
		}
		frames = append(frames, Concat(BytesToBits(chunk), meta))
	}
	return frames, nil
}

// EncodePacketFrame runs 206 Type 1 bits through FEC and the physical layer.
// Spec 2.2.0 §2.9.1 "Packet Contents ECC/FEC": 206 + 4 flush bits, rate 1/2
// -> 420 Type 2, P3 -> 368 Type 3, interleave, randomize, prepend the Packet
// sync burst.
func EncodePacketFrame(type1 []byte) Stages {
	var s Stages
	s.Type1 = Clone(type1)
	s.Type2 = ConvEncode(s.Type1)
	s.Type3 = Puncture(s.Type2, P3)
	finish(&s, s.Type3, SyncPacket)
	return s
}

// DecodedPacketFrame is the result of decoding one packet frame.
type DecodedPacketFrame struct {
	Stages
	Chunk     []byte // 25 bytes
	EOF       bool
	Counter   int // frame number (EOF = 0) or byte count (EOF = 1)
	Distance  int
	SyncValid bool
}

// DecodePacketFrame reverses EncodePacketFrame on a 384-bit frame.
func DecodePacketFrame(frame []byte) DecodedPacketFrame {
	var d DecodedPacketFrame
	d.SyncValid = BitsToUint(frame[:16]) == uint64(SyncPacket)
	d.Frame = frame
	d.Randomized = frame[16:]
	d.Type4 = Randomize(d.Randomized)
	d.Type3 = Deinterleave(d.Type4)
	t2 := Depuncture(d.Type3, P3, 420)
	d.Type1, d.Distance = ViterbiDecode(t2)
	d.Chunk = BitsToBytes(d.Type1[:200])
	d.EOF = d.Type1[200] == 1
	d.Counter = int(BitsToUint(d.Type1[201:206]))
	return d
}

// Packet reassembly errors.
var (
	ErrPacketIncomplete = errors.New("no frame with EOF set")
	ErrPacketSequence   = errors.New("packet frame counter out of sequence")
	ErrPacketByteCount  = errors.New("byte count of last frame is not 1..25")
)

// ReassemblePacket joins decoded packet frames into the Application Packet
// Data and checks the CRC. Spec 2.2.0 §2.9.1 and §2.9.2 "Packet
// Superframes". It returns the data without its CRC, whether the CRC is
// valid, and an error if the frames do not form a complete packet.
func ReassemblePacket(frames []DecodedPacketFrame) (data []byte, crcOK bool, err error) {
	var sp []byte
	for i, f := range frames {
		if f.EOF {
			if f.Counter < 1 || f.Counter > PacketChunk {
				return nil, false, ErrPacketByteCount
			}
			sp = append(sp, f.Chunk[:f.Counter]...)
			if len(sp) < 2 {
				return nil, false, ErrPacketIncomplete
			}
			data = sp[:len(sp)-2]
			return data, CRC16(sp) == 0, nil
		}
		if f.Counter != i {
			return nil, false, ErrPacketSequence
		}
		sp = append(sp, f.Chunk...)
	}
	return nil, false, ErrPacketIncomplete
}
