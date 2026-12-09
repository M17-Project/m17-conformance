package main

import (
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

func bitsList(l [][]byte) []vector.Bits {
	out := make([]vector.Bits, len(l))
	for i, b := range l {
		out[i] = bits(b)
	}
	return out
}

// packetSpecifier: the UTF-8-format data type specifier (spec 2.2.0 §3.3.2).
func (g *generator) packetSpecifier() {
	for _, c := range []struct {
		v    uint32
		desc string
	}{
		{0x00, "RAW (0x00): one byte."},
		{0x05, "SMS (0x05): one byte."},
		{0x7F, "127, the largest one-byte value."},
		{0x80, "128, the smallest two-byte value."},
		{0x7FF, "2047, the largest two-byte value."},
		{0x800, "2048, the smallest three-byte value."},
		{0xFFFF, "65535, the largest three-byte value."},
		{0x10000, "65536, the smallest four-byte value."},
		{1<<21 - 1, "2^21 - 1, the largest value the spec allows."},
	} {
		b, err := m17.EncodeDataTypeSpecifier(c.v)
		if err != nil {
			log.Fatal(err)
		}
		g.add(&vector.Vector{
			ID: fmt.Sprintf("packet/specifier/%06x", c.v), Layer: 1, Mode: "encode", Op: "data_type_specifier",
			SpecSections: []string{secPacketData},
			Description:  "Packet data type specifier " + c.desc + " Encoded in the UTF-8 format.",
			Tags:         []string{"packet", "specifier"},
			Inputs:       map[string]any{"value": int(c.v)},
			Expected:     map[string]any{"bytes": vector.FromBytes(b)},
			Stages:       []string{"bytes"}, Required: []string{"bytes"},
		})
	}
	// Decoding. Spec 2.2.0 §3.3.2: the layout "applies to every value from 0
	// to 2^21-1, including values that UTF-8 itself excludes", and "a
	// receiver shall treat a longer (overlong) form, or any other byte
	// sequence that does not follow this layout (for example, a missing or
	// unexpected continuation byte), as invalid." Inputs are the start of
	// Application Packet Data: the specifier and, where shown, a payload
	// byte after it, which is not part of the specifier.
	for _, c := range []struct {
		id, hex, desc string
	}{
		{"sms", "0548", "SMS (0x05) followed by payload byte 0x48."},
		{"7f", "7f41", "0x7F, the largest one-byte value (published example)."},
		{"80", "c28041", "0x80, the smallest two-byte value (published example)."},
		{"7ff", "dfbf41", "0x7FF (published example)."},
		{"800", "e0a08041", "0x800 (published example)."},
		{"ffff", "efbfbf41", "0xFFFF (published example)."},
		{"10000", "f090808041", "0x10000 (published example)."},
		{"1fffff", "f7bfbfbf41", "0x1FFFFF, the largest value (published example)."},
		{"d800", "eda08041", "0xD800: a UTF-16 surrogate, which UTF-8 excludes but the specifier allows."},
		{"110000", "f490808041", "0x110000: above 0x10FFFF, which UTF-8 excludes but the specifier allows."},
	} {
		b, _ := hex.DecodeString(c.hex)
		v, n, err := m17.DecodeDataTypeSpecifier(b)
		if err != nil || n != len(b)-1 {
			log.Fatalf("specifier %s: %d %d %v", c.id, v, n, err)
		}
		g.add(&vector.Vector{
			ID: "packet/specifier-decode/" + c.id, Layer: 1, Mode: "decode", Op: "data_type_specifier_decode",
			SpecSections: []string{secPacketData},
			Description:  "Decode the data type specifier at the start of " + c.hex + ": " + c.desc,
			Tags:         []string{"packet", "specifier"},
			Inputs:       map[string]any{"bytes": vector.FromBytes(b)},
			Expected:     map[string]any{"value": int(v), "length": n},
			Stages:       []string{"value", "length"}, Required: []string{"value"},
			DecoderExpectation: "exact",
		})
	}
	for _, c := range []struct {
		id, hex, desc string
	}{
		{"reject-overlong-0", "c080", "C0 80 is an overlong form of 0."},
		{"reject-overlong-7f", "c1bf", "C1 BF is an overlong form of 0x7F."},
		{"reject-overlong-7ff", "e09fbf", "E0 9F BF is an overlong form of 0x7FF."},
		{"reject-overlong-ffff", "f08fbfbf", "F0 8F BF BF is an overlong form of 0xFFFF."},
		{"reject-lone-continuation", "8041", "80 is a continuation byte where a first byte is expected."},
		{"reject-missing-continuation", "c241", "C2 starts a two-byte form, but 41 is not a continuation byte."},
		{"reject-missing-continuation-3", "e0a041", "E0 A0 starts a three-byte form, but 41 is not a continuation byte."},
		{"reject-truncated", "c2", "C2 starts a two-byte form, and the data ends."},
		{"reject-five-byte", "f888808080", "F8 would start a five-byte form, which the layout does not have (values stop at 2^21-1)."},
		{"reject-ff", "ff41", "FF is not a first byte in the layout."},
		{"reject-empty", "", "No bytes: there is no specifier."},
	} {
		b, _ := hex.DecodeString(c.hex)
		if _, _, err := m17.DecodeDataTypeSpecifier(b); err == nil {
			log.Fatalf("specifier %s accepted", c.id)
		}
		g.add(&vector.Vector{
			ID: "packet/specifier-decode/" + c.id, Layer: 1, Mode: "decode", Op: "data_type_specifier_decode",
			SpecSections: []string{secPacketData},
			Description:  c.desc + " A receiver shall treat it as invalid (spec 2.2.0 §3.3.2).",
			Tags:         []string{"packet", "specifier", "reject"},
			Inputs:       map[string]any{"bytes": vector.FromBytes(b)},
			Expected:     map[string]any{"rejected": true},
			Stages:       []string{"rejected"}, Required: []string{"rejected"},
			DecoderExpectation: "reject",
		})
	}
}

type smsCase struct {
	id, text, desc string
	tags           []string
}

func smsCases() []smsCase {
	maxText := strings.Repeat("0123456789", 82) + "X" // 821 characters: 1 + 821 + 1 = 823 bytes
	return []smsCase{
		{"one-char", "A", "One-character SMS.", nil},
		{"typical", "Hello from the M17 conformance vectors. 73!", "Typical short SMS.", nil},
		{"two-frames", "This message needs two packet frames", "SMS of 38 bytes of packet data: two frames.", nil},
		{"utf8", "Grüße, 73 de SP5WWP — 日本語 🙂", "SMS with non-ASCII UTF-8: 2-, 3- and 4-byte sequences.", []string{"utf8"}},
		{"max-length", maxText, "Longest SMS: 821 ASCII characters, 823 bytes of packet data, 33 frames.", []string{"max-length"}},
	}
}

// smsData: an SMS as Application Packet Data (spec 2.2.0 §3.3.2).
func (g *generator) smsData() {
	for _, c := range smsCases() {
		d, err := m17.SMSPacketData(c.text)
		if err != nil {
			log.Fatal(err)
		}
		g.add(&vector.Vector{
			ID: "packet/sms/" + c.id, Layer: 2, Mode: "encode", Op: "sms_encode",
			SpecSections: []string{secPacketData, secPacket},
			Description:  c.desc + " Text to Application Packet Data: specifier 0x05, UTF-8 text, null byte.",
			Tags:         append([]string{"packet", "sms"}, c.tags...),
			Inputs:       map[string]any{"text": c.text},
			Expected:     map[string]any{"data": vector.FromBytes(d)},
			Stages:       []string{"data"}, Required: []string{"data"},
			Annotations: map[string]any{"text_bytes": len(c.text), "data_bytes": len(d)},
		})
	}
}

type packetCase struct {
	id, desc string
	data     []byte
	tags     []string
}

func counting(n int, start byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func packetCases() []packetCase {
	var cs []packetCase
	for _, s := range smsCases() {
		d, _ := m17.SMSPacketData(s.text)
		cs = append(cs, packetCase{"sms-" + s.id, s.desc, d, append([]string{"sms"}, s.tags...)})
	}
	raw := func(n int) []byte { return append([]byte{m17.ProtocolRAW}, counting(n-1, 1)...) }
	spec4, _ := m17.EncodeDataTypeSpecifier(1<<21 - 1)
	cs = append(cs,
		packetCase{"raw-23", "RAW packet of 23 bytes: with its CRC exactly one full frame (byte count 25).", raw(23), []string{"boundary"}},
		packetCase{"raw-24", "RAW packet of 24 bytes: the CRC's last byte spills into a second frame (byte count 1).", raw(24), []string{"boundary"}},
		packetCase{"raw-48", "RAW packet of 48 bytes: two full frames.", raw(48), []string{"boundary"}},
		packetCase{"raw-799", "RAW packet of 799 bytes: 801 with CRC, 32 full frames and a last frame of 1 byte. The 32nd frame has counter 31.", raw(799), []string{"boundary"}},
		packetCase{"raw-823", "RAW packet of the maximum 823 bytes: 33 frames, the last full.", raw(823), []string{"boundary", "max-length"}},
		packetCase{"specifier-4byte", "Packet with a four-byte data type specifier (2^21 - 1); the CRC covers the specifier.",
			append(spec4, counting(10, 0x41)...), []string{"specifier"}},
	)
	return cs
}

// packetFrames: Layer 2 packet frames (spec 2.2.0 §2.9, §2.9.1).
func (g *generator) packetFrames() {
	secs := []string{secPacketMode, secPacket, secCRC, secConv, secPuncture, secInterleave, secRandomizer, secSync, secFrame}
	for _, c := range packetCases() {
		contents, err := m17.PacketContents(c.data)
		if err != nil {
			log.Fatal(err)
		}
		crc := m17.CRC16(c.data)
		var frames [][]byte
		var dec []m17.DecodedPacketFrame
		for _, t1 := range contents {
			s := m17.EncodePacketFrame(t1)
			frames = append(frames, s.Frame)
			dec = append(dec, m17.DecodePacketFrame(s.Frame))
		}
		got, ok, err := m17.ReassemblePacket(dec)
		if err != nil || !ok || string(got) != string(c.data) {
			log.Fatalf("packet %s does not round-trip", c.id)
		}
		ann := map[string]any{"data_bytes": len(c.data), "frames": len(frames)}
		g.add(&vector.Vector{
			ID: "packet/encode/" + c.id, Layer: 2, Mode: "encode", Op: "packet_encode",
			SpecSections: secs,
			Description:  c.desc + " Application Packet Data to the CRC, each frame's 206 Type 1 bits, and each 384-bit frame.",
			Tags:         append([]string{"packet"}, c.tags...),
			Inputs:       map[string]any{"data": vector.FromBytes(c.data)},
			Expected: map[string]any{
				"crc":      vector.FromUint(uint64(crc), 16),
				"contents": bitsList(contents),
				"frames":   bitsList(frames),
			},
			Stages: []string{"crc", "contents", "frames"}, Required: []string{"frames"},
			Annotations: ann,
		})
		g.add(&vector.Vector{
			ID: "packet/decode/" + c.id, Layer: 2, Mode: "decode", Op: "packet_decode",
			SpecSections: append(secs, secPacketSF),
			Description:  c.desc + " Error-free packet frames back to the Application Packet Data.",
			Tags:         append([]string{"packet"}, c.tags...),
			Inputs:       map[string]any{"frames": bitsList(frames)},
			Expected: map[string]any{
				"data":     vector.FromBytes(c.data),
				"crc_ok":   true,
				"complete": true,
			},
			Stages: []string{"complete", "crc_ok", "data"}, Required: []string{"complete", "crc_ok", "data"},
			DecoderExpectation: "exact",
			Annotations:        ann,
		})
		// Every stage of selected single frames.
		for i, t1 := range contents {
			last := i == len(contents)-1
			if !(i == 0 || last || i == 31) {
				continue
			}
			s := m17.EncodePacketFrame(t1)
			d := m17.DecodePacketFrame(s.Frame)
			id := fmt.Sprintf("%s-f%02d", c.id, i)
			fdesc := fmt.Sprintf("Frame %d of %d of packet %s: EOF %d, counter %d.", i, len(contents), c.id, map[bool]int{true: 1, false: 0}[d.EOF], d.Counter)
			g.add(&vector.Vector{
				ID: "packet/frame-encode/" + id, Layer: 2, Mode: "encode", Op: "packet_frame_encode",
				SpecSections: secs,
				Description:  fdesc + " 25-byte chunk, EOF and counter to the 384-bit frame, with every stage.",
				Tags:         []string{"packet", "packet-frame"},
				Inputs: map[string]any{
					"chunk":   vector.FromBytes(d.Chunk),
					"eof":     d.EOF,
					"counter": d.Counter,
				},
				Expected: map[string]any{
					"type1": bits(s.Type1), "type2": bits(s.Type2), "type3": bits(s.Type3),
					"type4": bits(s.Type4), "randomized": bits(s.Randomized), "frame": bits(s.Frame),
					"symbols": symbols(s.Frame),
				},
				Stages:   []string{"type1", "type2", "type3", "type4", "randomized", "frame", "symbols"},
				Required: []string{"frame"},
			})
			g.add(&vector.Vector{
				ID: "packet/frame-decode/" + id, Layer: 2, Mode: "decode", Op: "packet_frame_decode",
				SpecSections: secs,
				Description:  fdesc + " Error-free frame back to chunk, EOF and counter.",
				Tags:         []string{"packet", "packet-frame"},
				Inputs:       map[string]any{"frame": bits(s.Frame)},
				Expected: map[string]any{
					"type4": bits(d.Type4), "type3": bits(d.Type3), "type1": bits(d.Type1),
					"chunk": vector.FromBytes(d.Chunk), "eof": d.EOF, "counter": d.Counter,
				},
				Stages:             []string{"type4", "type3", "type1", "chunk", "eof", "counter"},
				Required:           []string{"chunk", "eof", "counter"},
				DecoderExpectation: "exact",
			})
		}
	}
}

const prbsInitNote = "From the PRBS9 initial state recommended by spec 2.2.0 Appendix G.1: cell 1 set to 1, cells 2-9 set to 0 (first 32 bits 0x08C272AC)."

// prbs9: the BERT generator's output (spec 2.2.0 Appendix G.1).
func (g *generator) prbs9() {
	p := m17.NewPRBS9()
	b := p.Bits(1022)
	g.add(&vector.Vector{
		ID: "prbs9/sequence", Layer: 1, Mode: "encode", Op: "prbs9",
		SpecSections: []string{secPRBS, secBERT},
		Description:  "First 1022 bits (two periods) of the M17 PRBS9 from its initial state.",
		Tags:         []string{"bert", "prbs9", "prbs9-init"},
		Inputs:       map[string]any{"count": len(b)},
		Expected:     map[string]any{"bits": bits(b)},
		Stages:       []string{"bits"}, Required: []string{"bits"},
		Annotations: map[string]any{"note": prbsInitNote},
	})
}

// bertFrames: BERT frames (spec 2.2.0 §2.10, §2.10.1).
func (g *generator) bertFrames() {
	secs := []string{secBERTMode, secBERT, secConv, secPuncture, secInterleave, secRandomizer, secSync, secFrame}
	p := m17.NewPRBS9()
	var seq [][]byte
	for i := 0; i < 520; i++ {
		seq = append(seq, p.Bits(m17.BERTBits))
	}
	for _, i := range []int{0, 1, 2, 510, 511} {
		s := m17.EncodeBERTFrame(seq[i])
		d := m17.DecodeBERTFrame(s.Frame)
		if string(d.Type1) != string(seq[i]) || d.Distance != 0 {
			log.Fatal("BERT frame does not round-trip")
		}
		desc := fmt.Sprintf("BERT frame %d: PRBS9 bits %d to %d.", i, 197*i, 197*i+196)
		g.add(&vector.Vector{
			ID: fmt.Sprintf("bert/frame-encode/%03d", i), Layer: 2, Mode: "encode", Op: "bert_frame_encode",
			SpecSections: secs,
			Description:  desc + " 197 Type 1 bits to the 384-bit frame, with every stage. P2 gives 369 bits; the last is discarded.",
			Tags:         []string{"bert"},
			Inputs:       map[string]any{"type1": bits(seq[i])},
			Expected: map[string]any{
				"type2": bits(s.Type2), "type3": bits(s.Type3), "type4": bits(s.Type4),
				"randomized": bits(s.Randomized), "frame": bits(s.Frame), "symbols": symbols(s.Frame),
			},
			Stages:   []string{"type2", "type3", "type4", "randomized", "frame", "symbols"},
			Required: []string{"frame"},
		})
		g.add(&vector.Vector{
			ID: fmt.Sprintf("bert/frame-decode/%03d", i), Layer: 2, Mode: "decode", Op: "bert_frame_decode",
			SpecSections: secs,
			Description:  desc + " Error-free frame back to the 197 Type 1 bits.",
			Tags:         []string{"bert"},
			Inputs:       map[string]any{"frame": bits(s.Frame)},
			Expected:     map[string]any{"type4": bits(d.Type4), "type3": bits(d.Type3), "type1": bits(d.Type1)},
			Stages:       []string{"type4", "type3", "type1"}, Required: []string{"type1"},
			DecoderExpectation: "exact",
		})
	}
	var frames [][]byte
	for i := 0; i < 3; i++ {
		frames = append(frames, m17.EncodeBERTFrame(seq[i]).Frame)
	}
	g.add(&vector.Vector{
		ID: "bert/encode/first-3", Layer: 2, Mode: "encode", Op: "bert_encode",
		SpecSections: append(secs, secPRBS),
		Description:  "The first three BERT frames of a transmission, from a PRBS9 in its initial state and not reset between frames.",
		Tags:         []string{"bert", "prbs9-init"},
		Inputs:       map[string]any{"frames": 3},
		Expected:     map[string]any{"contents": bitsList(seq[:3]), "frames": bitsList(frames)},
		Stages:       []string{"contents", "frames"}, Required: []string{"frames"},
		Annotations: map[string]any{"note": prbsInitNote},
	})
}
