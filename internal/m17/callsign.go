package m17

import (
	"errors"
	"strings"
)

// Address space boundaries. Spec 2.2.0 Appendix §A.3 "Encoded Addresses",
// Table "Address Space".
const (
	AddrReserved    uint64 = 0x000000000000
	AddrStandardMax uint64 = 0xEE6B27FFFFFF // "........." , 40^9 - 1
	AddrReserved2   uint64 = 0xEE6B28000000 // 40^9, Reserved "for future use"
	AddrHashMin     uint64 = 0xEE6B28000001 // "#A", Extended (hash)
	AddrHashMax     uint64 = 0xF46108FFFFFF // "#........", 40^9 + 40^8 - 1
	AddrExtendedMin uint64 = 0xF46109000000 // Extended, "for application use"
	AddrExtendedMax uint64 = 0xFFFFFFFFFFFE
	AddrBroadcast   uint64 = 0xFFFFFFFFFFFF
)

// Alphabet is the 40-character M17 alphabet, indexed by value.
// Spec 2.2.0 Appendix §A.1 "The M17 alphabet", Table "Callsign Alphabet":
// 0 space, 1-26 'A'-'Z', 27-36 '0'-'9', 37 '-', 38 '/', 39 '.'.
const Alphabet = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-/."

// MaxCallsignLen is the most characters a Standard callsign can hold, and
// MaxHashLen the most after the '#' of a hash address (Appendix §A.2).
const (
	MaxCallsignLen = 9
	MaxHashLen     = 8
)

// BroadcastText is the text of the BROADCAST address (Appendix §A.2).
const BroadcastText = "@ALL"

// Errors from EncodeCallsign. Spec 2.2.0 Appendix §A.2: "An encoder shall
// convert lowercase letters to uppercase, and shall reject a Standard
// callsign that contains a character not in the alphabet, is longer than
// nine characters, or has no character other than space."
var (
	ErrCallsignTooLong = errors.New("callsign too long")
	ErrCallsignInvalid = errors.New("character not in the M17 alphabet")
	ErrCallsignBlank   = errors.New("callsign has no character other than space")
)

// base40 encodes up to max characters, first character least significant,
// after converting lowercase letters to uppercase. Spec 2.2.0 Appendix §A.2.
func base40(s string, max int) (uint64, error) {
	if len(s) > max {
		return 0, ErrCallsignTooLong
	}
	var v uint64
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		d := strings.IndexByte(Alphabet, c)
		if d < 0 {
			return 0, ErrCallsignInvalid
		}
		v = v*40 + uint64(d)
	}
	if v == 0 {
		return 0, ErrCallsignBlank
	}
	return v, nil
}

// EncodeCallsign encodes text into a 48-bit address. Spec 2.2.0 Appendix
// §A.2 "Callsign Encoding":
//   - "The string @ALL encodes to the BROADCAST address." Lowercase is
//     converted first, so "@all" is the same string.
//   - "A # followed by up to eight characters is a hash address: the
//     characters after the # are encoded as a Standard callsign, under the
//     rules above, and 40^9 is added".
//   - Anything else is a Standard callsign of up to nine characters.
//
// Text forms for the other Extended addresses are left to applications, so
// this encoder has none.
func EncodeCallsign(cs string) (uint64, error) {
	if strings.EqualFold(cs, BroadcastText) {
		return AddrBroadcast, nil
	}
	if strings.HasPrefix(cs, "#") {
		v, err := base40(cs[1:], MaxHashLen)
		if err != nil {
			return 0, err
		}
		return AddrReserved2 + v, nil // 40^9 + v
	}
	return base40(cs, MaxCallsignLen)
}

// AddressCategory names the address-space region an address falls in.
// Spec 2.2.0 Appendix §A.3, Table "Address Space". Hash addresses are
// "extended"; IsHashAddress tells them apart.
func AddressCategory(addr uint64) string {
	switch {
	case addr == AddrReserved, addr == AddrReserved2:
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

// IsHashAddress reports whether addr is a hash address (Appendix §A.3).
func IsHashAddress(addr uint64) bool {
	return AddrHashMin <= addr && addr <= AddrHashMax
}

// DecodeCallsign decodes a Standard or hash address into text. Trailing
// spaces are removed: "A decoder does not produce trailing spaces: decoding
// ends when the remaining value is zero" (Appendix §A.2). "A decoder returns
// a hash address as # followed by the decoded characters." ok is false for
// other addresses: BROADCAST, Reserved, and Extended addresses for
// application use, whose text the spec leaves to the developer.
func DecodeCallsign(addr uint64) (cs string, ok bool) {
	prefix := ""
	switch {
	case IsHashAddress(addr):
		prefix, addr = "#", addr-AddrReserved2
	case AddressCategory(addr) != "standard":
		return "", false
	}
	var sb strings.Builder
	sb.WriteString(prefix)
	for addr > 0 {
		sb.WriteByte(Alphabet[addr%40])
		addr /= 40
	}
	return sb.String(), true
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
