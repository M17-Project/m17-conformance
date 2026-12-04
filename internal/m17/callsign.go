package m17

import (
	"errors"
	"strings"
)

// Address space boundaries. Spec 2.1.1 Appendix §A.3 "Encoded Addresses".
const (
	AddrReserved    uint64 = 0x000000000000
	AddrStandardMax uint64 = 0xEE6B27FFFFFF // "........." , 40^9 - 1
	AddrExtendedMin uint64 = 0xEE6B28000000
	AddrExtendedMax uint64 = 0xFFFFFFFFFFFE
	AddrBroadcast   uint64 = 0xFFFFFFFFFFFF
)

// Alphabet is the 40-character M17 alphabet, indexed by value.
// Spec 2.1.1 Appendix §A.1 "The M17 alphabet", Table "Callsign Alphabet":
// 0 space, 1-26 'A'-'Z', 27-36 '0'-'9', 37 '-', 38 '/', 39 '.'.
const Alphabet = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-/."

// MaxCallsignLen is the most characters an address can hold (Appendix §A.1).
const MaxCallsignLen = 9

// ErrCallsignTooLong is returned for more than nine characters. The spec does
// not say what an encoder must do in that case (see FINDINGS.md).
var ErrCallsignTooLong = errors.New("callsign longer than 9 characters")

// charValue maps a character to its alphabet value. The alphabet table says
// value 0 (space) is "also, any invalid character", so characters outside the
// alphabet, including lowercase letters, encode as 0.
func charValue(c byte) uint64 {
	if i := strings.IndexByte(Alphabet, c); i >= 0 {
		return uint64(i)
	}
	return 0
}

// EncodeCallsign encodes up to nine characters into a 48-bit address.
// The first character goes in the least significant position (base 40).
// Spec 2.1.1 Appendix §A.2 "Callsign Encoding".
func EncodeCallsign(cs string) (uint64, error) {
	if len(cs) > MaxCallsignLen {
		return 0, ErrCallsignTooLong
	}
	var addr uint64
	for i := len(cs) - 1; i >= 0; i-- {
		addr = addr*40 + charValue(cs[i])
	}
	return addr, nil
}

// AddressCategory names the address-space region an address falls in.
// Spec 2.1.1 Appendix §A.3, Table "Address Space".
func AddressCategory(addr uint64) string {
	switch {
	case addr == AddrReserved:
		return "reserved"
	case addr <= AddrStandardMax:
		return "standard"
	case addr <= AddrExtendedMax:
		return "extended"
	case addr == AddrBroadcast:
		return "broadcast"
	}
	return "invalid" // more than 48 bits
}

// DecodeCallsign decodes a standard address into text. Trailing spaces are
// removed, because they do not change the encoded value (Appendix §A.2).
// ok is false outside the standard range, where the spec leaves decoding to
// the developer.
func DecodeCallsign(addr uint64) (cs string, ok bool) {
	if AddressCategory(addr) != "standard" {
		return "", false
	}
	var sb strings.Builder
	for addr > 0 {
		sb.WriteByte(Alphabet[addr%40])
		addr /= 40
	}
	return strings.TrimRight(sb.String(), " "), true
}

// AddressBytes returns the 6-byte big-endian form of an address
// (Appendix §A.2, last rule).
func AddressBytes(addr uint64) []byte {
	b := make([]byte, 6)
	for i := 5; i >= 0; i-- {
		b[i] = byte(addr)
		addr >>= 8
	}
	return b
}
