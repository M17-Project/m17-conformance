package main

import (
	"fmt"
	"log"
	"math/rand"
	"reflect"
	"strings"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

func (g *generator) layer1() {
	g.crcPublished()
	g.callsigns()
	g.golay()
	g.convolutional()
	g.puncturing()
	g.viterbi()
	g.interleaver()
	g.randomizer()
	g.symbolMapping()
}

func seed(n int64) *int64 { return &n }

func patternBits(name string, n int, r *rand.Rand) []byte {
	b := make([]byte, n)
	for i := range b {
		switch name {
		case "zeros":
		case "ones":
			b[i] = 1
		case "alternating":
			b[i] = byte(1 - i%2)
		case "impulse":
			if i == 0 {
				b[i] = 1
			}
		case "random":
			b[i] = byte(r.Intn(2))
		default:
			log.Fatalf("unknown pattern %s", name)
		}
	}
	return b
}

// --- CRC ---------------------------------------------------------------

func (g *generator) crcVector(id, desc string, data []byte, tags []string, sections ...string) {
	g.add(&vector.Vector{
		ID: "crc16/" + id, Layer: 1, Mode: "encode", Op: "crc16",
		SpecSections: append([]string{secCRC}, sections...),
		Description:  desc,
		Tags:         append([]string{"crc"}, tags...),
		Inputs:       map[string]any{"data": vector.FromBytes(data)},
		Expected:     map[string]any{"crc": vector.FromUint(uint64(m17.CRC16(data)), 16)},
		Stages:       []string{"crc"},
		Required:     []string{"crc"},
	})
}

func (g *generator) crcPublished() {
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	published := []struct {
		id, desc string
		data     []byte
		want     uint16
	}{
		{"published-empty", "Spec CRC test vector: empty input.", nil, 0xFFFF},
		{"published-ascii-a", `Spec CRC test vector: ASCII "A".`, []byte("A"), 0x206E},
		{"published-ascii-123456789", `Spec CRC test vector: ASCII "123456789".`, []byte("123456789"), 0x772B},
		{"published-bytes-00-ff", "Spec CRC test vector: bytes 0x00 to 0xFF.", all, 0x1C31},
	}
	for _, p := range published {
		if got := m17.CRC16(p.data); got != p.want {
			log.Fatalf("CRC %s: generator gives %04X, spec publishes %04X", p.id, got, p.want)
		}
		g.crcVector(p.id, p.desc, p.data, []string{"published"})
	}
}

// --- Callsigns -----------------------------------------------------------

type callsignCase struct {
	id, callsign, desc string
	tags               []string
	sections           []string
}

func (g *generator) callsigns() {
	cases := []callsignCase{
		{"published-ab1cd", "AB1CD", "Worked example from Appendix A.2 (0x9FDD51).", []string{"published"}, nil},
		{"published-n0call", "N0CALL", "Signer callsign from the stream signature test vector (spec 3.2.4, Table \"Stream Signature Test Vector -- Hash Input\"): 0x00004B13D106.", []string{"published"}, []string{secSig}},
		{"published-w1aw", "W1AW", "Destination from the stream signature test vector (spec 3.2.4): 0x0000001680B7.", []string{"published"}, []string{secSig}},
		{"shortest-a", "A", "Shortest callsign: one character, address 0x000000000001.", []string{"boundary"}, []string{secAddrSpace}},
		{"longest-dots", ".........", "Nine dots: the largest standard address, 0xEE6B27FFFFFF.", []string{"boundary"}, []string{secAddrSpace}},
		{"longest-9-chars", "N0CALL-12", "A nine-character callsign.", []string{"boundary"}, nil},
		{"alphabet-a-i", "ABCDEFGHI", "Alphabet coverage: A to I.", []string{"alphabet"}, nil},
		{"alphabet-j-r", "JKLMNOPQR", "Alphabet coverage: J to R.", []string{"alphabet"}, nil},
		{"alphabet-s-z-0", "STUVWXYZ0", "Alphabet coverage: S to Z and 0.", []string{"alphabet"}, nil},
		{"alphabet-1-9", "123456789", "Alphabet coverage: 1 to 9.", []string{"alphabet"}, nil},
		{"alphabet-punct", "A-/.", "Alphabet coverage: hyphen, slash, dot (values 37, 38, 39).", []string{"alphabet"}, nil},
		{"suffix-p", "N0CALL/P", "Portable suffix.", []string{"suffix"}, nil},
		{"suffix-m", "N0CALL/M", "Mobile suffix.", []string{"suffix"}, nil},
		{"ssid-style", "N0CALL-7", "Hyphenated suffix.", []string{"suffix"}, nil},
		{"reflector-module", "M17-M17 C", "Reflector module designation with an embedded space (Appendix A.1 example).", []string{"special"}, nil},
		{"echo", "ECHO", "Unit command ECHO (Appendix A.1 example).", []string{"special"}, nil},
		{"unlink", "UNLINK", "Unit command UNLINK (Appendix A.1 example).", []string{"special"}, nil},
		{"trailing-spaces", "ABC      ", "Trailing spaces do not change the address: same as \"ABC\" (Appendix A.2).", []string{"spaces"}, nil},
		{"embedded-space", "A B", "Embedded space encodes as value 0.", []string{"spaces"}, nil},
		{"lowercase", "n0call", "Lowercase letters are converted to uppercase: same address as N0CALL (spec 2.2.0 Appendix A.2).", []string{"case"}, nil},
		{"broadcast-all", "@ALL", "The string @ALL encodes to the BROADCAST address 0xFFFFFFFFFFFF (spec 2.2.0 Appendix A.2).", []string{"broadcast"}, []string{secAddrSpace}},
		{"broadcast-all-lowercase", "@all", "@all is @ALL after lowercase letters are converted: the BROADCAST address (spec 2.2.0 Appendix A.2).", []string{"broadcast", "case"}, []string{secAddrSpace}},
		{"hash-min", "#A", "Hash address: the characters after # are encoded as a Standard callsign and 40^9 is added. #A is the lowest, 0xEE6B28000001 (spec 2.2.0 Appendix A.2, A.3).", []string{"hash", "boundary"}, []string{secAddrSpace}},
		{"hash-abc", "#ABC", "Hash address #ABC: 40^9 + the Standard address of ABC (spec 2.2.0 Appendix A.2).", []string{"hash"}, []string{secAddrSpace}},
		{"hash-max", "#........", "Hash address with eight characters, the most allowed: #........ is the highest, 0xF46108FFFFFF (spec 2.2.0 Appendix A.2, A.3).", []string{"hash", "boundary"}, []string{secAddrSpace}},
		{"hash-lowercase", "#a", "Lowercase after # is converted to uppercase: same address as #A (spec 2.2.0 Appendix A.2).", []string{"hash", "case"}, []string{secAddrSpace}},
	}
	// Inputs an encoder shall reject. Spec 2.2.0 Appendix A.2: "An encoder
	// shall convert lowercase letters to uppercase, and shall reject a
	// Standard callsign that contains a character not in the alphabet, is
	// longer than nine characters, or has no character other than space."
	// A hash address is "a # followed by up to eight characters", encoded
	// "under the rules above".
	rejects := []callsignCase{
		{"reject-empty", "", "Empty input has no character other than space: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "spaces"}, nil},
		{"reject-only-space", " ", "A callsign of only spaces would encode to the reserved address 0: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "spaces"}, []string{secAddrSpace}},
		{"reject-nine-spaces", "         ", "Nine spaces: no character other than space, rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "spaces"}, nil},
		{"reject-invalid-char", "N0CALL!", "! is not in the alphabet: rejected, not encoded as space or skipped (spec 2.2.0 Appendix A.1, A.2).", []string{"reject"}, nil},
		{"reject-invalid-middle", "A@B", "@ is not in the alphabet, and A@B is not @ALL: rejected (spec 2.2.0 Appendix A.2).", []string{"reject"}, nil},
		{"reject-all-suffix", "@ALLX", "Only the exact string @ALL is the BROADCAST text; @ALLX has a character not in the alphabet: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "broadcast"}, nil},
		{"reject-ten-chars", "ABCDEFGHIJ", "Ten characters, more than nine: rejected, not truncated (spec 2.2.0 Appendix A.2).", []string{"reject", "boundary"}, nil},
		{"reject-hash-empty", "#", "# with nothing after it: the characters after # have no character other than space, so rejected; its would-be address 0xEE6B28000000 is Reserved (spec 2.2.0 Appendix A.2, A.3).", []string{"reject", "hash"}, []string{secAddrSpace}},
		{"reject-hash-space", "# ", "# followed only by a space: rejected, like a blank Standard callsign (spec 2.2.0 Appendix A.2).", []string{"reject", "hash", "spaces"}, []string{secAddrSpace}},
		{"reject-hash-nine", "#ABCDEFGHI", "Nine characters after #, more than eight: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "hash", "boundary"}, nil},
		{"reject-hash-hash", "##A", "A second # is not in the alphabet: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "hash"}, nil},
		{"reject-hash-invalid", "#AB!", "! after # is not in the alphabet: rejected (spec 2.2.0 Appendix A.2).", []string{"reject", "hash"}, nil},
	}
	for _, c := range rejects {
		if a, err := m17.EncodeCallsign(c.callsign); err == nil {
			log.Fatalf("%s: generator encodes %q to %X, want rejection", c.id, c.callsign, a)
		}
		g.add(&vector.Vector{
			ID: "callsign/encode/" + c.id, Layer: 1, Mode: "encode", Op: "callsign_encode",
			SpecSections: append([]string{secAlphabet, secCallEnc}, c.sections...), Description: c.desc,
			Tags:     append([]string{"callsign"}, c.tags...),
			Inputs:   map[string]any{"callsign": c.callsign},
			Expected: map[string]any{"rejected": true},
			Stages:   []string{"rejected"}, Required: []string{"rejected"},
		})
	}
	for _, c := range cases {
		addr, err := m17.EncodeCallsign(c.callsign)
		if err != nil {
			log.Fatal(err)
		}
		// Published values: the A.2 worked example, the signature test vector
		// (3.2.5) and the ends of the hash row of the A.3 "Address Space" table.
		published := map[string]uint64{"published-ab1cd": 0x9FDD51, "published-n0call": 0x00004B13D106, "published-w1aw": 0x0000001680B7,
			"hash-min": 0xEE6B28000001, "hash-max": 0xF46108FFFFFF, "broadcast-all": 0xFFFFFFFFFFFF}
		if want, ok := published[c.id]; ok && addr != want {
			log.Fatalf("%s: generator gives %X, spec publishes %X", c.id, addr, want)
		}
		secs := append([]string{secAlphabet, secCallEnc}, c.sections...)
		g.add(&vector.Vector{
			ID: "callsign/encode/" + c.id, Layer: 1, Mode: "encode", Op: "callsign_encode",
			SpecSections: secs, Description: c.desc,
			Tags:     append([]string{"callsign"}, c.tags...),
			Inputs:   map[string]any{"callsign": c.callsign},
			Expected: map[string]any{"address": vector.FromUint(addr, 48)},
			Stages:   []string{"address"}, Required: []string{"address"},
			Annotations: map[string]any{"address_decimal": fmt.Sprint(addr)},
		})
		// Decode vectors for the cases that decode to text: Standard and hash
		// addresses. Inputs that only differ in case or trailing spaces
		// duplicate another case's address and get none.
		cat := m17.AddressCategory(addr)
		cs, ok := m17.DecodeCallsign(addr)
		if !ok || c.id == "trailing-spaces" || strings.Contains(c.id, "lowercase") {
			continue
		}
		desc := "Decode of: " + c.desc + " Trailing spaces are not part of the expected text."
		if m17.IsHashAddress(addr) {
			desc = "Decode of: " + c.desc + " A decoder returns a hash address as # followed by the decoded characters (spec 2.2.0 Appendix A.2)."
		}
		g.add(&vector.Vector{
			ID: "callsign/decode/" + c.id, Layer: 1, Mode: "decode", Op: "callsign_decode",
			SpecSections: append(secs, secAddrSpace),
			Description:  desc,
			Tags:         append([]string{"callsign"}, c.tags...),
			Inputs:       map[string]any{"address": vector.FromUint(addr, 48)},
			Expected:     map[string]any{"category": cat, "callsign": cs},
			Stages:       []string{"category", "callsign"}, Required: []string{"callsign"},
			DecoderExpectation: "exact",
		})
	}
	// Address-space categories that do not decode to text.
	special := []struct {
		id   string
		addr uint64
		cat  string
		desc string
	}{
		{"reserved-zero", m17.AddrReserved, "reserved", "Address 0 is reserved."},
		{"reserved-40-9", m17.AddrReserved2, "reserved", "Address 0xEE6B28000000 (40^9) is Reserved, for future use (spec 2.2.0 Appendix A.3, Table \"Address Space\")."},
		{"extended-min", m17.AddrExtendedMin, "extended", "Lowest extended (application use) address, 0xF46109000000 (spec 2.2.0 Appendix A.3)."},
		{"extended-max", m17.AddrExtendedMax, "extended", "Highest extended (application use) address."},
		{"broadcast", m17.AddrBroadcast, "broadcast", "The BROADCAST address 0xFFFFFFFFFFFF, valid only as a destination."},
		{"standard-max", m17.AddrStandardMax, "standard", "Largest standard address."},
	}
	for _, s := range special {
		exp := map[string]any{"category": s.cat}
		stages := []string{"category"}
		if s.cat == "standard" {
			cs, _ := m17.DecodeCallsign(s.addr)
			exp["callsign"] = cs
			stages = append(stages, "callsign")
		}
		v := &vector.Vector{
			ID: "callsign/decode/" + s.id, Layer: 1, Mode: "decode", Op: "callsign_decode",
			SpecSections: []string{secAddrSpace},
			Description:  s.desc + " Decoders report the address category.",
			Tags:         []string{"callsign", "address-space"},
			Inputs:       map[string]any{"address": vector.FromUint(s.addr, 48)},
			Expected:     exp, Stages: stages, Required: []string{"category"},
			DecoderExpectation: "exact",
		}
		if s.cat == "extended" {
			// The spec leaves decoding of Extended addresses other than hash
			// addresses to the developer (A.3), so the result is recorded, not
			// judged (FINDINGS.md F-007, decided 2026-12-03).
			v.Description = s.desc + " The spec leaves decoding of Extended addresses other than hash addresses to the developer, so the decoder's output is recorded, not judged."
			v.Expected, v.Stages, v.Required = map[string]any{}, nil, nil
			v.DecoderExpectation = "unspecified"
			v.Annotations = map[string]any{"category": "extended"}
		}
		g.add(v)
	}
}

// --- Golay ---------------------------------------------------------------

func (g *generator) golay() {
	words := []uint16{0x000, 0xFFF, 0xA5C, 0x123, 0x800, 0x001}
	enc := func(id, desc string, d uint16, tags ...string) {
		g.add(&vector.Vector{
			ID: "golay/encode/" + id, Layer: 1, Mode: "encode", Op: "golay24_encode",
			SpecSections: []string{secGolay}, Description: desc,
			Tags:     append([]string{"golay"}, tags...),
			Inputs:   map[string]any{"data": vector.FromUint(uint64(d), 12)},
			Expected: map[string]any{"codeword": vector.FromUint(uint64(m17.GolayEncode(d)), 24)},
			Stages:   []string{"codeword"}, Required: []string{"codeword"},
		})
	}
	enc("all-zeros", "Data 0x000.", 0x000)
	enc("all-ones", "Data 0xFFF.", 0xFFF)
	for i := 0; i < 12; i++ {
		enc(fmt.Sprintf("single-bit-%02d", 11-i), fmt.Sprintf("Single data bit %d set (row %d of the printed G matrix).", 11-i, i+1), 1<<uint(11-i), "single-bit")
	}
	enc("pattern-a5c", "Data 0xA5C.", 0xA5C)
	enc("pattern-123", "Data 0x123.", 0x123)

	for wi, d := range words {
		cw := m17.GolayEncode(d)
		for nerr := 0; nerr <= 4; nerr++ {
			reps := 1
			if nerr >= 3 {
				reps = 2
			}
			for rep := 0; rep < reps; rep++ {
				s := int64(1000 + 100*wi + 10*nerr + rep)
				r := rand.New(rand.NewSource(s))
				rx := cw
				positions := r.Perm(24)[:nerr]
				for _, p := range positions {
					rx ^= 1 << uint(p)
				}
				id := fmt.Sprintf("golay/decode/%03x-%derr", d, nerr)
				if reps > 1 {
					id += fmt.Sprintf("-%d", rep+1)
				}
				v := &vector.Vector{
					ID: id, Layer: 1, Mode: "decode", Op: "golay24_decode",
					SpecSections: []string{secGolay},
					Tags:         []string{"golay", "fec"},
					Inputs:       map[string]any{"codeword": vector.FromUint(uint64(rx), 24)},
					Seed:         seed(s),
					Annotations: map[string]any{
						"transmitted_codeword": vector.FromUint(uint64(cw), 24),
						"error_positions":      fmt.Sprint(positions) + " (bit numbers, 0 = LSB)",
					},
				}
				data, _, ok := m17.GolayDecode(rx)
				if nerr <= 3 {
					if !ok || data != d {
						log.Fatalf("%s: generator failed to correct", id)
					}
					v.Description = fmt.Sprintf("Codeword for 0x%03X with %d bit errors; within the code's correcting power of 3.", d, nerr)
					v.Expected = map[string]any{"data": vector.FromUint(uint64(d), 12), "uncorrectable": false}
					v.Stages = []string{"data", "uncorrectable"}
					v.Required = []string{"data"}
					v.DecoderExpectation = "corrected"
					if nerr == 0 {
						v.DecoderExpectation = "exact"
					}
				} else {
					if ok {
						log.Fatalf("%s: 4 errors not detected", id)
					}
					if n := m17.GolayCodewordsAt(rx, 4); n < 2 {
						log.Fatalf("%s: %d codewords at distance 4, want more than one", id, n)
					}
					v.Description = fmt.Sprintf("Codeword for 0x%03X with 4 bit errors: equally close to more than one codeword, so a decoder should report it rather than return one of them (spec 2.2.0 Appendix D).", d)
					v.Expected = map[string]any{"uncorrectable": true}
					v.Stages = []string{"uncorrectable"}
					v.Required = []string{"uncorrectable"}
					v.DecoderExpectation = "flag_error"
				}
				g.add(v)
			}
		}
	}
}

// --- Convolutional code ----------------------------------------------------

var frameKinds = []struct {
	name     string
	type1    int
	pattern  string
	punct    []byte
	sections []string
}{
	{"lsf", 240, "P1", m17.P1, []string{secLSFFEC}},
	{"stream", 144, "P2", m17.P2, []string{secStream}},
	{"packet", 206, "P3", m17.P3, []string{secPacket}},
	{"bert", 197, "P2", m17.P2, []string{secBERT}},
}

func punctureByName(n string) []byte {
	switch n {
	case "P1":
		return m17.P1
	case "P2":
		return m17.P2
	case "P3":
		return m17.P3
	}
	log.Fatalf("unknown puncture %s", n)
	return nil
}

func (g *generator) convolutional() {
	for ki, k := range frameKinds {
		for pi, pat := range []string{"zeros", "ones", "impulse", "random"} {
			s := int64(2000 + 10*ki + pi)
			in := patternBits(pat, k.type1, rand.New(rand.NewSource(s)))
			v := &vector.Vector{
				ID: fmt.Sprintf("conv/encode/%s-%s", k.name, pat), Layer: 1, Mode: "encode", Op: "conv_encode",
				SpecSections: append([]string{secConv}, k.sections...),
				Description:  fmt.Sprintf("Rate 1/2, K=5 convolutional encoding of %d %s-frame Type 1 bits (%s). The encoder appends the 4 zero flush bits itself, giving %d Type 2 bits.", k.type1, k.name, pat, 2*(k.type1+4)),
				Tags:         []string{"conv", k.name},
				Inputs:       map[string]any{"type1": bits(in)},
				Expected:     map[string]any{"type2": bits(m17.ConvEncode(in))},
				Stages:       []string{"type2"}, Required: []string{"type2"},
			}
			if pat == "random" {
				v.Seed = seed(s)
			}
			g.add(v)
		}
	}
}

func (g *generator) puncturing() {
	for ki, k := range frameKinds {
		n := 2 * (k.type1 + 4)
		for pi, pat := range []string{"ones", "alternating", "random"} {
			s := int64(3000 + 10*ki + pi)
			in := patternBits(pat, n, rand.New(rand.NewSource(s)))
			out := m17.Puncture(in, k.punct)
			desc := fmt.Sprintf("%s puncturing of %d %s-frame Type 2 bits (%s) to %d Type 3 bits.", k.pattern, n, k.name, pat, len(out))
			if k.name == "bert" {
				desc += " For BERT frames the spec then discards the last bit to leave 368; that step is not part of this vector."
			}
			v := &vector.Vector{
				ID: fmt.Sprintf("puncture/%s-%s-%s", strings_lower(k.pattern), k.name, pat), Layer: 1, Mode: "encode", Op: "puncture",
				SpecSections: append([]string{secPuncture}, k.sections...),
				Description:  desc,
				Tags:         []string{"puncture", k.name},
				Inputs:       map[string]any{"type2": bits(in), "pattern": k.pattern},
				Expected:     map[string]any{"type3": bits(out)},
				Stages:       []string{"type3"}, Required: []string{"type3"},
			}
			if pat == "random" {
				v.Seed = seed(s)
			}
			g.add(v)
		}
	}
}

func strings_lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// --- Viterbi ---------------------------------------------------------------

// isolatedErrors places n single-bit errors in a span of length L, one in each
// of n equal slots, away from the slot edges so no two are close together.
func isolatedErrors(r *rand.Rand, length, n int) []int {
	slot := length / n
	margin := slot / 4
	var pos []int
	for i := 0; i < n; i++ {
		pos = append(pos, i*slot+margin+r.Intn(slot-2*margin))
	}
	return pos
}

func (g *generator) viterbi() {
	for ki, k := range frameKinds[:3] { // BERT shares P2 with stream; added in phase 2
		punct := punctureByName(k.pattern)
		n2 := 2 * (k.type1 + 4)
		type Level struct {
			name  string
			count int     // isolated errors
			rate  float64 // random errors, if count == 0
		}
		levels := []Level{
			{"clean", 0, 0}, {"isolated-2", 2, 0}, {"isolated-4", 4, 0}, {"isolated-8", 8, 0},
			{"isolated-16", 16, 0}, {"random-5pct", 0, 0.05}, {"random-10pct", 0, 0.10}, {"random-20pct", 0, 0.20},
		}
		for li, lv := range levels {
			s := int64(4000 + 100*ki + li)
			r := rand.New(rand.NewSource(s))
			info := patternBits("random", k.type1, r)
			t3 := m17.Puncture(m17.ConvEncode(info), punct)
			rx := m17.Clone(t3)
			var positions []int
			switch {
			case lv.count > 0:
				positions = isolatedErrors(r, len(rx), lv.count)
			case lv.rate > 0:
				for i := range rx {
					if r.Float64() < lv.rate {
						positions = append(positions, i)
					}
				}
			}
			for _, p := range positions {
				rx[p] ^= 1
			}
			t2 := m17.Depuncture(rx, punct, n2)
			got, dist := m17.ViterbiDecode(t2)
			closest := m17.ViterbiClosestPaths(t2)
			// Corrected: the transmitted path is the only path at the minimum
			// distance, so every hard-decision ML decoder that starts and ends
			// in state 0 must return it, whatever its tie-breaking.
			// (Until 2026-12-03 this checked two tie-breaking rules instead,
			// which does not prove uniqueness; see FINDINGS-closed.md F-103.)
			corrected := reflect.DeepEqual(got, info) && dist == len(positions) && closest == 1
			v := &vector.Vector{
				ID: fmt.Sprintf("viterbi/%s-%s", k.name, lv.name), Layer: 1, Mode: "decode", Op: "viterbi_decode",
				SpecSections: append([]string{secConv, secPuncture}, k.sections...),
				Tags:         []string{"viterbi", "fec", k.name},
				Inputs:       map[string]any{"type3": bits(rx), "pattern": k.pattern, "type1_bits": k.type1},
				Seed:         seed(s),
				Annotations: map[string]any{
					"error_count":     len(positions),
					"error_positions": fmt.Sprint(positions) + " (Type 3 bit indexes, 0 = first)",
					"original_type1":  bits(info),
				},
			}
			switch {
			case lv.count == 0 && lv.rate == 0:
				v.Description = fmt.Sprintf("Error-free %s-frame Type 3 bits (%s punctured). The decoder depunctures, decodes and drops the 4 flush bits.", k.name, k.pattern)
				v.Expected = map[string]any{"type1": bits(info)}
				v.DecoderExpectation = "exact"
			case lv.count > 0 && corrected:
				v.Description = fmt.Sprintf("%s-frame Type 3 bits with %d isolated single-bit errors, each in its own %d-bit slot. The transmitted path is the only path at the minimum distance, so a hard-decision maximum-likelihood decoder that starts and ends in state 0 must recover it.", k.name, lv.count, len(rx)/lv.count)
				v.Expected = map[string]any{"type1": bits(info)}
				v.DecoderExpectation = "corrected"
			default:
				v.Description = fmt.Sprintf("%s-frame Type 3 bits with %d errors (%s). This is at or past the correction limit, so the decoded bits are not specified: outputs are recorded for information. Frame-level CRCs (Layer 4) decide whether a frame is accepted.", k.name, len(positions), lv.name)
				v.Expected = map[string]any{}
				v.DecoderExpectation = "unspecified"
				v.Tags = append(v.Tags, "past-limit")
				v.Annotations["generator_corrected"] = corrected
				v.Annotations["closest_paths"] = closest
			}
			for key := range v.Expected {
				v.Stages = append(v.Stages, key)
				v.Required = append(v.Required, key)
			}
			g.add(v)
		}
	}
}

// --- Interleaver -----------------------------------------------------------

func (g *generator) interleaver() {
	for i := 0; i < m17.FrameBits; i++ {
		in := make([]byte, m17.FrameBits)
		in[i] = 1
		g.add(&vector.Vector{
			ID: fmt.Sprintf("interleave/single-bit-%03d", i), Layer: 1, Mode: "encode", Op: "interleave",
			SpecSections: []string{secInterleave},
			Description:  fmt.Sprintf("Identity check: only input bit %d set; it must appear at output bit %d = (45*%d + 92*%d^2) mod 368.", i, m17.QPP(i), i, i),
			Tags:         []string{"interleave", "single-bit"},
			Inputs:       map[string]any{"bits": bits(in)},
			Expected:     map[string]any{"interleaved": bits(m17.Interleave(in))},
			Stages:       []string{"interleaved"}, Required: []string{"interleaved"},
		})
	}
	r := rand.New(rand.NewSource(5000))
	in := patternBits("random", m17.FrameBits, r)
	g.add(&vector.Vector{
		ID: "interleave/random", Layer: 1, Mode: "encode", Op: "interleave",
		SpecSections: []string{secInterleave}, Description: "Random 368-bit input.",
		Tags:   []string{"interleave"},
		Inputs: map[string]any{"bits": bits(in)}, Seed: seed(5000),
		Expected: map[string]any{"interleaved": bits(m17.Interleave(in))},
		Stages:   []string{"interleaved"}, Required: []string{"interleaved"},
	})
	g.add(&vector.Vector{
		ID: "deinterleave/random", Layer: 1, Mode: "decode", Op: "deinterleave",
		SpecSections: []string{secInterleave},
		Description:  "Deinterleave a random 368-bit input. (The QPP permutation is its own inverse, so this equals interleaving.)",
		Tags:         []string{"interleave"},
		Inputs:       map[string]any{"bits": bits(in)}, Seed: seed(5000),
		Expected: map[string]any{"deinterleaved": bits(m17.Deinterleave(in))},
		Stages:   []string{"deinterleaved"}, Required: []string{"deinterleaved"},
		DecoderExpectation: "exact",
	})
}

// --- Randomizer --------------------------------------------------------------

func (g *generator) randomizer() {
	zeros := make([]byte, m17.FrameBits)
	out := m17.Randomize(zeros)
	if !reflect.DeepEqual(m17.BitsToBytes(out), m17.RandomizerSeq) {
		log.Fatal("randomizer of zeros is not the sequence")
	}
	for pi, pat := range []string{"zeros", "ones", "random"} {
		s := int64(6000 + pi)
		in := patternBits(pat, m17.FrameBits, rand.New(rand.NewSource(s)))
		desc := fmt.Sprintf("Randomize 368 payload bits (%s).", pat)
		if pat == "zeros" {
			desc = "All-zero input: the output is the randomizer sequence itself (Appendix B)."
		}
		v := &vector.Vector{
			ID: "randomize/" + pat, Layer: 1, Mode: "encode", Op: "randomize",
			SpecSections: []string{secRandomizer, secRandSeq}, Description: desc,
			Tags:     []string{"randomize"},
			Inputs:   map[string]any{"bits": bits(in)},
			Expected: map[string]any{"randomized": bits(m17.Randomize(in))},
			Stages:   []string{"randomized"}, Required: []string{"randomized"},
		}
		if pat == "random" {
			v.Seed = seed(s)
		}
		g.add(v)
	}
	in := patternBits("random", m17.FrameBits, rand.New(rand.NewSource(6010)))
	g.add(&vector.Vector{
		ID: "derandomize/random", Layer: 1, Mode: "decode", Op: "derandomize",
		SpecSections: []string{secRandomizer, secRandSeq},
		Description:  "Derandomize 368 received bits (the same XOR as randomizing).",
		Tags:         []string{"randomize"},
		Inputs:       map[string]any{"bits": bits(in)}, Seed: seed(6010),
		Expected: map[string]any{"derandomized": bits(m17.Randomize(in))},
		Stages:   []string{"derandomized"}, Required: []string{"derandomized"},
		DecoderExpectation: "exact",
	})
}

// --- Dibit / symbol mapping ------------------------------------------------------

func (g *generator) symbolMapping() {
	cases := []struct {
		id, desc string
		b        []byte
		secs     []string
		tags     []string
	}{
		{"published-b4", "Spec example: byte 0xB4 is sent as -1, -3, +3, +1.", []byte{0xB4}, nil, []string{"published"}},
		{"all-dibits", "Dibits 00, 01, 10, 11 (byte 0x1B): +1, +3, -1, -3.", []byte{0x1B}, nil, nil},
		{"sync-lsf", "LSF sync burst 0x55F7.", []byte{0x55, 0xF7}, []string{secSync}, []string{"published", "sync"}},
		{"sync-bert", "BERT sync burst 0xDF55.", []byte{0xDF, 0x55}, []string{secSync}, []string{"published", "sync"}},
		{"sync-stream", "Stream sync burst 0xFF5D.", []byte{0xFF, 0x5D}, []string{secSync}, []string{"published", "sync"}},
		{"sync-packet", "Packet sync burst 0x75FF.", []byte{0x75, 0xFF}, []string{secSync}, []string{"published", "sync"}},
		{"eot-pattern", "End of Transmission pattern 0x555D.", []byte{0x55, 0x5D}, []string{secEOT}, []string{"published", "eot"}},
	}
	want := map[string][]int{
		"published-b4": {-1, -3, +3, +1},
		"sync-lsf":     {+3, +3, +3, +3, -3, -3, +3, -3},
		"sync-bert":    {-3, +3, -3, -3, +3, +3, +3, +3},
		"sync-stream":  {-3, -3, -3, -3, +3, +3, -3, +3},
		"sync-packet":  {+3, -3, +3, +3, -3, -3, -3, -3},
		"eot-pattern":  {+3, +3, +3, +3, +3, +3, -3, +3},
	}
	for _, c := range cases {
		b := m17.BytesToBits(c.b)
		sym := symbols(b)
		if w, ok := want[c.id]; ok && !reflect.DeepEqual(w, sym) {
			log.Fatalf("symbols %s: generator gives %v, spec publishes %v", c.id, sym, w)
		}
		secs := append([]string{secDibit}, c.secs...)
		tags := append([]string{"symbols"}, c.tags...)
		g.add(&vector.Vector{
			ID: "symbols/encode/" + c.id, Layer: 1, Mode: "encode", Op: "bits_to_symbols",
			SpecSections: secs, Description: c.desc, Tags: tags,
			Inputs:   map[string]any{"bits": vector.FromBytes(c.b)},
			Expected: map[string]any{"symbols": sym},
			Stages:   []string{"symbols"}, Required: []string{"symbols"},
		})
		g.add(&vector.Vector{
			ID: "symbols/decode/" + c.id, Layer: 1, Mode: "decode", Op: "symbols_to_bits",
			SpecSections: secs, Description: c.desc, Tags: tags,
			Inputs:   map[string]any{"symbols": sym},
			Expected: map[string]any{"bits": vector.FromBytes(c.b)},
			Stages:   []string{"bits"}, Required: []string{"bits"},
			DecoderExpectation: "exact",
		})
	}
}
