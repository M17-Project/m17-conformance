package main

import (
	"bytes"
	"fmt"
	"log"
	"math/rand"
	"sort"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

// Layer 4: decoder robustness. Each vector says what a receiver must do with
// a damaged or unusual input.

func (g *generator) layer4() {
	g.lsfErrors()
	g.lsfBadCRC()
	g.streamErrors()
	g.packetFrameErrors()
	g.packetRejects()
	g.reservedType()
	g.truncated()
	g.bertReceiver()
}

// reframe rebuilds the physical frame from (possibly corrupted) pre-interleave
// bits, as EncodeLSF and the others do.
func reframe(preInterleave []byte, sync uint16) []byte {
	return m17.Concat(m17.UintToBits(uint64(sync), 16), m17.Randomize(m17.Interleave(preInterleave)))
}

func flip(b []byte, pos []int) []byte {
	out := m17.Clone(b)
	for _, p := range pos {
		out[p] ^= 1
	}
	return out
}

// burstInFrame returns the pre-interleave (Type 3) indexes hit by n
// consecutive errors starting at transmitted payload bit start.
func burstInFrame(start, n int) []int {
	var pos []int
	for i := start; i < start+n; i++ {
		pos = append(pos, m17.QPP(i)) // Interleave: out[π(i)] = in[i], and π is its own inverse
	}
	sort.Ints(pos)
	return pos
}

type errLevel struct {
	name  string
	count int  // isolated errors
	burst bool // count consecutive transmitted bits instead
	at    int  // burst start (transmitted payload bit)
}

var frameErrLevels = []errLevel{
	{"isolated-1", 1, false, 0},
	{"isolated-4", 4, false, 0},
	{"isolated-8", 8, false, 0},
	{"isolated-16", 16, false, 0},
	{"isolated-24", 24, false, 0},
	{"isolated-40", 40, false, 0},
	{"burst-8", 8, true, 100},
	{"burst-16", 16, true, 200},
	{"burst-32", 32, true, 40},
}

func (lv errLevel) positions(r *rand.Rand, n int) []int {
	if lv.burst {
		return burstInFrame(lv.at, lv.count)
	}
	return isolatedErrors(r, n, lv.count)
}

// viterbiVerdict reports whether a hard-decision ML decoder must recover info
// from the damaged Type 3 bits: decoded equals info, the distance equals the
// number of errors, and no other path is as close.
func viterbiVerdict(t3 []byte, pattern []byte, n2 int, info []byte, nerr int) (corrected bool, closest int) {
	t2 := m17.Depuncture(t3, pattern, n2)
	got, dist := m17.ViterbiDecode(t2)
	closest = m17.ViterbiClosestPaths(t2)
	return bytes.Equal(got, info) && dist == nerr && closest == 1, closest
}

func lsfFields(l m17.LSD) map[string]any {
	return map[string]any{
		"dst":  vector.FromUint(l.Dst, 48),
		"src":  vector.FromUint(l.Src, 48),
		"type": vector.FromUint(uint64(l.Type), 16),
		"meta": vector.FromBytes(l.Meta[:]),
	}
}

func (g *generator) lsfErrors() {
	for ci, cid := range []string{"voice-basic", "voice-meta-gnss"} {
		var lc lsfCase
		for _, c := range lsfCases() {
			if c.id == cid {
				lc = c
			}
		}
		l := lc.lsd()
		lsf := l.LSFBytes()
		s := m17.EncodeLSF(lsf)
		for li, lv := range frameErrLevels {
			sd := int64(9000 + 100*ci + li)
			r := rand.New(rand.NewSource(sd))
			pos := lv.positions(r, 368)
			t3 := flip(s.Type3, pos)
			frame := reframe(t3, m17.SyncLSF)
			corrected, closest := viterbiVerdict(t3, m17.P1, 488, s.Type1, len(pos))
			d := m17.DecodeLSF(frame)
			if d.CRCOK && !bytes.Equal(d.LSF, lsf) {
				log.Fatalf("lsf errors %s %s: generator accepted a wrong LSF", cid, lv.name)
			}
			fields := lsfFields(l)
			v := &vector.Vector{
				ID: fmt.Sprintf("robust/lsf-errors/%s-%s", cid, lv.name), Layer: 4, Mode: "decode", Op: "lsf_decode",
				SpecSections: []string{secLSFFEC, secLSF, secCRC, secConv, secPuncture, secInterleave},
				Tags:         []string{"lsf", "bit-errors"},
				Inputs:       map[string]any{"frame": bits(frame)},
				Seed:         seed(sd),
				Annotations: map[string]any{
					"lsf_vector":      "lsf/encode/" + cid,
					"error_count":     len(pos),
					"error_positions": fmt.Sprint(pos) + " (Type 3 bit indexes, before interleaving)",
					"closest_paths":   closest,
				},
			}
			kind := fmt.Sprintf("%d isolated errors, each in its own slot of the 368 Type 3 bits", lv.count)
			if lv.burst {
				kind = fmt.Sprintf("a burst of %d consecutive transmitted bits from payload bit %d, spread by the interleaver", lv.count, lv.at)
			}
			if corrected {
				v.Description = fmt.Sprintf("LSF %s with %s. The transmitted path is the only closest path, so the decoder must recover the LSF and its CRC must check.", cid, kind)
				v.Expected = fields
				v.Expected["crc_ok"] = true
				v.DecoderExpectation = "corrected"
			} else {
				v.Description = fmt.Sprintf("LSF %s with %s: past what the code is sure to correct. The receiver must either recover the right LSF or reject it by its CRC; it must never accept a wrong one.", cid, kind)
				v.Expected = map[string]any{"crc_ok": false}
				alt := lsfFields(l)
				alt["crc_ok"] = true
				v.Alternatives = []map[string]any{alt}
				v.DecoderExpectation = "corrected_or_reject"
				v.Annotations["generator_result"] = map[bool]string{true: "recovered", false: "rejected"}[d.CRCOK]
			}
			for _, k := range []string{"dst", "src", "type", "meta", "crc_ok"} {
				if _, ok := v.Expected[k]; ok {
					v.Stages = append(v.Stages, k)
					v.Required = append(v.Required, k)
				}
			}
			g.add(v)
		}
	}
}

func (g *generator) lsfBadCRC() {
	l := lsfByID("voice-basic")
	for _, c := range []struct {
		id, desc string
		bit      int // bit of the 240-bit LSF to flip before FEC
	}{
		{"crc-msb", "the most significant CRC bit flipped", 224},
		{"crc-lsb", "the least significant CRC bit flipped", 239},
		{"dst-bit", "a DST bit flipped after the CRC was computed", 20},
		{"meta-bit", "a META bit flipped after the CRC was computed", 200},
	} {
		bad := m17.BitsToBytes(flip(m17.BytesToBits(l), []int{c.bit}))
		s := m17.EncodeLSF(bad)
		if _, _, ok := m17.ParseLSF(bad); ok {
			log.Fatal("bad CRC case has a good CRC")
		}
		g.add(&vector.Vector{
			ID: "robust/lsf-bad-crc/" + c.id, Layer: 4, Mode: "decode", Op: "lsf_decode",
			SpecSections: []string{secLSF, secCRC},
			Description:  "Error-free LSF frame whose contents fail the CRC: " + c.desc + ". The receiver must reject the LSF.",
			Tags:         []string{"lsf", "bad-crc"},
			Inputs:       map[string]any{"frame": bits(s.Frame)},
			Expected:     map[string]any{"crc_ok": false},
			Stages:       []string{"crc_ok"}, Required: []string{"crc_ok"},
			DecoderExpectation: "reject",
			Annotations:        map[string]any{"lsf_vector": "lsf/encode/voice-basic", "flipped_lsf_bit": c.bit},
		})
	}
}

func (g *generator) streamErrors() {
	lsf := lsfByID("voice-meta-gnss")
	pl := counting(16, 0x30)
	const cnt, fn = 2, 2
	s := m17.EncodeStreamFrame(lsf, cnt, fn, pl)
	type sc struct {
		name, desc string
		lich       []int // combined-bit indexes in the LICH (0..95)
		payload    errLevel
	}
	cases := []sc{
		{"lich-1-per-word", "one error in each of the four LICH Golay words", []int{5, 30, 50, 90}, errLevel{}},
		{"lich-3-per-word", "three errors in each of the four LICH Golay words", []int{0, 11, 23, 24, 35, 47, 48, 59, 71, 72, 83, 95}, errLevel{}},
		{"lich-4-in-word-1", "four errors in the second LICH Golay word: detected, not correctable", []int{25, 30, 40, 46}, errLevel{}},
		{"payload-isolated-4", "four isolated errors in the stream contents", nil, errLevel{"", 4, false, 0}},
		{"payload-isolated-8", "eight isolated errors in the stream contents", nil, errLevel{"", 8, false, 0}},
		{"payload-isolated-12", "twelve isolated errors in the stream contents", nil, errLevel{"", 12, false, 0}},
		{"both-3-and-8", "three errors in one LICH word and eight in the contents", []int{60, 61, 62}, errLevel{"", 8, false, 0}},
	}
	for i, c := range cases {
		sd := int64(9500 + i)
		r := rand.New(rand.NewSource(sd))
		comb := flip(s.Combined, c.lich)
		var ppos []int
		if c.payload.count > 0 {
			ppos = isolatedErrors(r, 272, c.payload.count)
			for _, p := range ppos {
				comb[96+p] ^= 1
			}
		}
		frame := reframe(comb, m17.SyncStream)
		// LICH: words with <= 3 errors are corrected; a word with 4 errors is
		// detected (extended Golay, minimum distance 8).
		lichOK := true
		perWord := [4]int{}
		for _, p := range c.lich {
			perWord[p/24]++
		}
		for _, n := range perWord {
			if n > 4 {
				log.Fatal("more than 4 errors in a Golay word")
			}
			if n == 4 {
				lichOK = false
			}
		}
		payCorrected, closest := viterbiVerdict(comb[96:], m17.P2, 296, s.Type1, len(ppos))
		if !payCorrected {
			continue // keep only cases with a single right answer
		}
		d := m17.DecodeStreamFrame(frame)
		if d.LICHOK != lichOK || d.FN != fn || !bytes.Equal(d.Payload, pl) {
			log.Fatalf("stream errors %s: generator disagrees with its verdict", c.name)
		}
		v := &vector.Vector{
			ID: "robust/stream-errors/" + c.name, Layer: 4, Mode: "decode", Op: "stream_decode",
			SpecSections: []string{secStream, secGolay, secConv, secPuncture, secInterleave},
			Tags:         []string{"stream", "bit-errors"},
			Inputs:       map[string]any{"frame": bits(frame)},
			Seed:         seed(sd),
			Annotations: map[string]any{
				"lsf_vector":               "lsf/encode/voice-meta-gnss",
				"lich_error_positions":     fmt.Sprint(c.lich) + " (bit indexes of the 96 encoded LICH bits)",
				"contents_error_positions": fmt.Sprint(ppos) + " (Type 3 bit indexes of the 272 contents bits)",
				"closest_paths":            closest,
			},
		}
		if lichOK {
			v.Description = "Stream frame with " + c.desc + ". Every error is within what the codes correct: the receiver must recover the LICH and the contents."
			v.Expected = map[string]any{"lich_ok": true, "lich_cnt": cnt, "lich_chunk": vector.FromBytes(lsf[5*cnt : 5*cnt+5]),
				"fn": vector.FromUint(fn, 16), "payload": vector.FromBytes(pl)}
			v.Stages = []string{"lich_ok", "lich_cnt", "lich_chunk", "fn", "payload"}
			// lich_ok is compared if the decoder reports it, but not required:
			// the corrected data is what matters (as for golay/decode).
			v.Required = []string{"lich_cnt", "lich_chunk", "fn", "payload"}
			v.DecoderExpectation = "corrected"
		} else {
			v.Description = "Stream frame with " + c.desc + ". The receiver must report the LICH as uncorrectable (and not use its chunk), and still recover the contents."
			v.Expected = map[string]any{"lich_ok": false, "fn": vector.FromUint(fn, 16), "payload": vector.FromBytes(pl)}
			v.Stages = []string{"lich_ok", "fn", "payload"}
			v.Required = v.Stages
			v.DecoderExpectation = "flag_error"
		}
		g.add(v)
	}
}

func (g *generator) packetFrameErrors() {
	data, _ := m17.SMSPacketData("Hello from the M17 conformance vectors. 73!")
	contents, _ := m17.PacketContents(data)
	t1 := contents[0]
	s := m17.EncodePacketFrame(t1)
	d0 := m17.DecodePacketFrame(s.Frame)
	for li, lv := range frameErrLevels {
		sd := int64(9600 + li)
		r := rand.New(rand.NewSource(sd))
		pos := lv.positions(r, 368)
		t3 := flip(s.Type3, pos)
		corrected, closest := viterbiVerdict(t3, m17.P3, 420, t1, len(pos))
		if !corrected {
			continue // a packet frame has no CRC of its own; past the limit is judged at packet level
		}
		frame := reframe(t3, m17.SyncPacket)
		g.add(&vector.Vector{
			ID: "robust/packet-frame-errors/" + lv.name, Layer: 4, Mode: "decode", Op: "packet_frame_decode",
			SpecSections: []string{secPacket, secConv, secPuncture, secInterleave},
			Description:  fmt.Sprintf("First packet frame of packet/encode/sms-typical with %d errors (%s). The transmitted path is the only closest path: the receiver must recover the frame.", len(pos), lv.name),
			Tags:         []string{"packet", "bit-errors"},
			Inputs:       map[string]any{"frame": bits(frame)},
			Expected:     map[string]any{"chunk": vector.FromBytes(d0.Chunk), "eof": d0.EOF, "counter": d0.Counter},
			Stages:       []string{"chunk", "eof", "counter"}, Required: []string{"chunk", "eof", "counter"},
			DecoderExpectation: "corrected",
			Seed:               seed(sd),
			Annotations:        map[string]any{"error_positions": fmt.Sprint(pos) + " (Type 3 bit indexes)", "closest_paths": closest},
		})
	}
}

// packetTx builds packet transmission symbols from explicit frame contents.
func packetTx(lsf []byte, contents [][]byte, eot bool) []int {
	out := m17.Preamble(m17.SyncLSF)
	out = append(out, m17.BitsToSymbols(m17.EncodeLSF(lsf).Frame)...)
	for _, c := range contents {
		out = append(out, m17.BitsToSymbols(m17.EncodePacketFrame(c).Frame)...)
	}
	if eot {
		out = append(out, m17.BitsToSymbols(m17.EOTBits())...)
	}
	return out
}

func (g *generator) packetRejects() {
	lsf := lsfByID("packet-basic")
	data, _ := m17.SMSPacketData("This message needs two packet frames")
	contents, _ := m17.PacketContents(data)
	secs := append([]string{secPacketMode, secPacket, secPacketSF, secCRC}, txSecs...)
	notDelivered := []map[string]any{{"packet_complete": false}}

	// Bad packet CRC: a data bit flipped after the CRC was computed.
	bad := [][]byte{flip(contents[0], []int{60}), contents[1]}
	g.add(&vector.Vector{
		ID: "robust/packet/bad-crc", Layer: 4, Mode: "decode", Op: "tx_decode",
		SpecSections: secs,
		Description:  "Two-frame SMS packet whose data fails the packet CRC (one data bit flipped after the CRC was computed; the frames themselves are error-free). The receiver must not deliver it.",
		Tags:         []string{"packet", "bad-crc", "tx"},
		Inputs:       map[string]any{"symbols": packetTx(lsf, bad, true)},
		Expected:     map[string]any{"packet_crc_ok": false},
		Stages:       []string{"packet_crc_ok"}, Required: []string{"packet_crc_ok"},
		Alternatives:       notDelivered,
		DecoderExpectation: "reject",
		Annotations:        map[string]any{"packet_vector": "packet/encode/sms-two-frames", "flipped_type1_bit": "frame 0, bit 60"},
	})

	// The same packet with heavy errors in its second frame.
	s := m17.EncodePacketFrame(contents[1])
	r := rand.New(rand.NewSource(9700))
	pos := isolatedErrors(r, 368, 40)
	t3 := flip(s.Type3, pos)
	sym := m17.Preamble(m17.SyncLSF)
	sym = append(sym, m17.BitsToSymbols(m17.EncodeLSF(lsf).Frame)...)
	sym = append(sym, m17.BitsToSymbols(m17.EncodePacketFrame(contents[0]).Frame)...)
	sym = append(sym, m17.BitsToSymbols(reframe(t3, m17.SyncPacket))...)
	sym = append(sym, m17.BitsToSymbols(m17.EOTBits())...)
	gr, _ := m17.DecodeTransmission(sym)
	if gr.PacketComplete && gr.PacketCRCOK && !bytes.Equal(gr.PacketData, data) {
		log.Fatal("generator delivered a wrong packet")
	}
	g.add(&vector.Vector{
		ID: "robust/packet/frame-past-limit", Layer: 4, Mode: "decode", Op: "tx_decode",
		SpecSections: secs,
		Description:  "Two-frame SMS packet with 40 isolated errors in its last frame, past what the code is sure to correct. The receiver must deliver the right data or nothing.",
		Tags:         []string{"packet", "bit-errors", "tx"},
		Inputs:       map[string]any{"symbols": sym},
		Expected:     map[string]any{"packet_crc_ok": false},
		Stages:       []string{"packet_crc_ok"}, Required: []string{"packet_crc_ok"},
		Alternatives: []map[string]any{{"packet_complete": false},
			{"packet_complete": true, "packet_crc_ok": true, "packet_data": vector.FromBytes(data)}},
		DecoderExpectation: "corrected_or_reject",
		Seed:               seed(9700),
		Annotations: map[string]any{"error_positions": fmt.Sprint(pos) + " (Type 3 bit indexes of frame 1)",
			"generator_result": map[bool]string{true: "recovered", false: "rejected"}[gr.PacketCRCOK && gr.PacketComplete]},
	})

	// Missing frames.
	long, _ := m17.PacketContents(append([]byte{m17.ProtocolRAW}, counting(70, 1)...))
	for _, c := range []struct {
		id, desc string
		frames   [][]byte
	}{
		{"missing-last-frame", "Three-frame packet whose last frame (the one with EOF set) is missing; EoT follows.", long[:2]},
		{"missing-middle-frame", "Three-frame packet whose second frame is missing.", [][]byte{long[0], long[2]}},
	} {
		g.add(&vector.Vector{
			ID: "robust/packet/" + c.id, Layer: 4, Mode: "decode", Op: "tx_decode",
			SpecSections: secs,
			Description:  c.desc + " The receiver must not deliver a packet.",
			Tags:         []string{"packet", "truncated", "tx"},
			Inputs:       map[string]any{"symbols": packetTx(lsf, c.frames, true)},
			Expected:     map[string]any{"packet_complete": false},
			Stages:       []string{"packet_complete"}, Required: []string{"packet_complete"},
			Alternatives:       []map[string]any{{"packet_crc_ok": false}},
			DecoderExpectation: "reject",
		})
	}

	// Complete packet but no EoT. Spec 2.2.0 §1.4: a receiver shall not
	// require the EoT marker; §2.9: a packet is complete when its last frame
	// (EOF set) is received and the packet CRC is good (FINDINGS F-016).
	g.add(&vector.Vector{
		ID: "robust/packet/no-eot", Layer: 4, Mode: "decode", Op: "tx_decode",
		SpecSections: append([]string{secTx}, secs...),
		Description:  "Complete two-frame SMS packet, CRC good, but the transmission ends without an EoT marker. A receiver does not need the EoT: the packet is complete at its EOF frame and must be delivered (spec 2.2.0 §1.4, §2.9).",
		Tags:         []string{"packet", "truncated", "tx"},
		Inputs:       map[string]any{"symbols": packetTx(lsf, contents, false)},
		Expected: map[string]any{"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true,
			"packet_complete": true, "packet_crc_ok": true, "packet_data": vector.FromBytes(data)},
		Stages:             []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
		Required:           []string{"packet_complete", "packet_crc_ok", "packet_data"},
		DecoderExpectation: "exact",
	})
}

// reservedType: TYPE values the spec marks reserved. Spec 2.2.0 §3.1.2:
// "Reserved bits shall be set to zero by the transmitter and ignored by the
// receiver. They are never a reason to discard a transmission." Reserved
// values: no voice playback for a reserved Data Type or an unsupported
// Encryption Type or key length; no delivery of such a payload as if
// unencrypted; a reserved META type is ignored and "does not stop
// reception"; a Packet Mode transmission whose Encryption Type is not None
// is discarded (FINDINGS F-012). tx_decode reports frames, not playback, so
// the playback rules are recorded, not judged.
func (g *generator) reservedType() {
	src := addr("N0CALL")
	pl := streamPayloads(3)
	secs := append([]string{secType, secStreamMode, secStream}, txSecs...)
	for _, c := range []struct {
		id, desc string
		t        m17.Type
		judged   bool
	}{
		{"reserved-bits-set", "Voice stream whose TYPE has all four reserved bits (15..12) set. The receiver must ignore them and decode the stream as usual.",
			m17.Type{Stream: true, DataType: 2, Reserved: 0xF}, true},
		{"data-type-00", "Stream whose Data Type is 00 (Reserved). A receiver shall not play it as voice (spec 2.2.0 §3.1.2); tx_decode reports frames, not playback, so the output is recorded, not judged.",
			m17.Type{Stream: true, DataType: 0}, false},
		{"encryption-type-11", "Voice stream whose Encryption Type is 11 (reserved). A reserved Encryption Type counts as unsupported: not played as voice, and not delivered as if unencrypted (spec 2.2.0 §3.1.2). tx_decode reports frames, not playback, so the output is recorded, not judged.",
			m17.Type{Stream: true, DataType: 2, EncType: 3}, false},
		{"scrambler-subtype-11", "Voice stream, scrambler encryption with subtype 11 (reserved key length). A reserved key length counts as unsupported (spec 2.2.0 §3.1.2). tx_decode reports frames, not playback, so the output is recorded, not judged.",
			m17.Type{Stream: true, DataType: 2, EncType: 1, EncSubtype: 3}, false},
		{"meta-type-11", "Voice stream with Encryption Type None and META type 11 (Reserved). A receiver shall ignore the META field, which does not stop reception: the stream decodes as usual (spec 2.2.0 §3.1.2).",
			m17.Type{Stream: true, DataType: 2, EncSubtype: 3}, true},
	} {
		l := m17.LSD{Dst: addr("ECHO"), Src: src, Type: c.t.Pack()}
		lsf := l.LSFBytes()
		sym := m17.StreamTransmission(lsf, pl, 0)
		v := &vector.Vector{
			ID: "robust/type/" + c.id, Layer: 4, Mode: "decode", Op: "tx_decode",
			SpecSections: secs,
			Description:  c.desc,
			Tags:         []string{"type", "reserved", "tx", "stream"},
			Inputs:       map[string]any{"symbols": sym},
			Annotations:  map[string]any{"type": typeAnnotation(c.t), "type_value": fmt.Sprintf("0x%04X", c.t.Pack())},
		}
		if c.judged {
			r, _ := m17.DecodeTransmission(sym)
			v.Expected = map[string]any{"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true,
				"fns": fnList(r.FNs), "payloads": bytesList(r.Payloads), "eos": true}
			v.Stages = []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"}
			v.Required = v.Stages
			v.DecoderExpectation = "exact"
		} else {
			v.DecoderExpectation = "unspecified"
		}
		g.add(v)
	}
	// Packet Mode: Data Type and Signed Stream are Reserved (§3.3.1), so
	// they too are ignored.
	l := m17.LSD{Dst: addr("N0CALL"), Src: src, Type: m17.Type{DataType: 3, Signed: true, Reserved: 0x5}.Pack()}
	lsf := l.LSFBytes()
	data, _ := m17.SMSPacketData("Reserved bits are ignored")
	sym, _ := m17.PacketTransmission(lsf, data)
	g.add(&vector.Vector{
		ID: "robust/type/packet-reserved-fields-set", Layer: 4, Mode: "decode", Op: "tx_decode",
		SpecSections: append([]string{secType, secPacketType, secPacketMode, secPacket}, txSecs...),
		Description:  "Packet transmission whose TYPE sets fields that are reserved in Packet Mode (Data Type 11, Signed Stream 1) and reserved bits 14 and 12. The receiver must ignore them and deliver the packet.",
		Tags:         []string{"type", "reserved", "tx", "packet"},
		Inputs:       map[string]any{"symbols": sym},
		Expected: map[string]any{"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true,
			"packet_complete": true, "packet_crc_ok": true, "packet_data": vector.FromBytes(data)},
		Stages:             []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
		Required:           []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
		DecoderExpectation: "exact",
		Annotations:        map[string]any{"type_value": fmt.Sprintf("0x%04X", l.Type)},
	})
	l = m17.LSD{Dst: addr("N0CALL"), Src: src, Type: m17.Type{EncType: 2}.Pack()}
	lsf = l.LSFBytes()
	sym, _ = m17.PacketTransmission(lsf, data)
	g.add(&vector.Vector{
		ID: "robust/type/packet-encrypted", Layer: 4, Mode: "decode", Op: "tx_decode",
		SpecSections: append([]string{secType, secPacketType}, txSecs...),
		Description:  "Packet transmission whose TYPE says AES encryption. \"A receiver shall discard a Packet Mode transmission whose Encryption Type is not None\" (spec 2.2.0 §3.1.2): the packet must not be delivered.",
		Tags:         []string{"type", "reserved", "tx", "packet"},
		Inputs:       map[string]any{"symbols": sym},
		Expected:     map[string]any{"packet_complete": false},
		Stages:       []string{"packet_complete"}, Required: []string{"packet_complete"},
		DecoderExpectation: "reject",
		Annotations:        map[string]any{"type_value": fmt.Sprintf("0x%04X", l.Type)},
	})
}

func (g *generator) truncated() {
	lsf := lsfByID("voice-basic")
	pl := streamPayloads(8)
	secs := append([]string{secStreamMode, secStream}, txSecs...)
	head := append(m17.Preamble(m17.SyncLSF), m17.BitsToSymbols(m17.EncodeLSF(lsf).Frame)...)
	eot := m17.BitsToSymbols(m17.EOTBits())
	for _, c := range []struct {
		id, desc string
		n        int
		last     bool
		eot      bool
	}{
		{"no-eot", "Voice transmission of 8 frames, the last with the end-of-stream bit, but no EoT marker.", 8, true, false},
		{"no-last-frame", "Voice transmission cut after 6 of 8 frames: no frame has the end-of-stream bit; EoT follows.", 6, false, true},
		{"cut-off", "Voice transmission cut after 6 of 8 frames with no end-of-stream frame and no EoT.", 6, false, false},
	} {
		sym := append(append([]int(nil), head...), m17.StreamFramesSymbols(lsf, pl[:c.n], 0, 0, c.last)...)
		if c.eot {
			sym = append(sym, eot...)
		}
		r, err := m17.DecodeTransmission(sym)
		if err != nil {
			log.Fatal(err)
		}
		g.add(&vector.Vector{
			ID: "robust/truncated/" + c.id, Layer: 4, Mode: "decode", Op: "tx_decode",
			SpecSections: secs,
			Description:  c.desc + " The receiver must deliver every frame it received, with the right frame numbers, and report whether the end-of-stream frame was seen. What it does after the signal stops is not specified.",
			Tags:         []string{"stream", "truncated", "tx"},
			Inputs:       map[string]any{"symbols": sym},
			Expected: map[string]any{"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true,
				"fns": fnList(r.FNs), "payloads": bytesList(r.Payloads), "eos": c.last},
			Stages:             []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
			Required:           []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
			DecoderExpectation: "exact",
		})
	}
}

// bertReceiver: the BERT receiver of spec 2.2.0 Appendix G.2, given the
// decoded PRBS bits. §G.2.3: "The receiver shall count the bit errors among
// the last 128 bits compared since synchronization (a sliding window,
// updated with each bit). When this count reaches 25, the synchronization
// process starts anew." Errors while synchronizing are not counted
// (§G.2.1), so a resync shows in the reported error count.
func (g *generator) bertReceiver() {
	secs := []string{secPRBSRx, secPRBS, secBERT}
	every := func(from, n, step int) []int {
		var r []int
		for i := 0; i < n; i++ {
			r = append(r, from+i*step)
		}
		return r
	}
	type bc struct {
		id, desc string
		skip     int // generator bits to skip (receiver joins mid-sequence)
		n        int
		errs     int   // isolated random errors after bit 100
		at       []int // or errors at these positions
		drop     bool  // remove one frame's worth of bits in the middle
		want     int   // expected error count
		resyncs  int   // resyncs the generator's receiver must make
	}
	for i, c := range []bc{
		{id: "clean-start", desc: "Error-free PRBS9 bits of 4 BERT frames from the generator's initial state.", n: 4 * 197},
		{id: "clean-joined", desc: "Error-free PRBS9 bits of 4 BERT frames, starting at bit 1000 of the sequence (the receiver joins mid-transmission and must self-synchronize).", skip: 1000, n: 4 * 197},
		{id: "errors-10", desc: "PRBS9 bits of 10 BERT frames with 10 isolated bit errors, all after synchronization and never 25 in 128 bits.", skip: 50, n: 10 * 197, errs: 10, want: 10},
		{id: "errors-40", desc: "PRBS9 bits of 10 BERT frames with 40 isolated bit errors, all after synchronization and never 25 in 128 bits.", skip: 50, n: 10 * 197, errs: 40, want: 40},
		{id: "window-24", desc: "24 bit errors 4 bits apart from bit 300, then 3 more 200 bits later. Never 25 in 128 bits, so no resync: all 27 are counted (spec 2.2.0 G.2.3; a receiver resyncing at more than 18 would count fewer).", skip: 50, n: 6 * 197, at: append(every(300, 24, 4), every(600, 3, 4)...), want: 27},
		{id: "window-25", desc: "28 bit errors 4 bits apart from bit 300. The count reaches 25 at the 25th, so synchronization starts anew and the last 3, received while synchronizing, are not counted: 25 (spec 2.2.0 G.2.1, G.2.3).", skip: 50, n: 6 * 197, at: every(300, 28, 4), want: 25, resyncs: 1},
		{id: "window-sliding", desc: "30 bit errors 4 bits apart from bit 340. A sliding 128-bit window reaches 25 at the 25th error and resyncs, so 25 are counted (spec 2.2.0 G.2.3). Counting in fixed blocks of 128 bits from synchronization would split them and count all 30.", skip: 50, n: 6 * 197, at: every(340, 30, 4), want: 25, resyncs: 1},
		{id: "dropped-frame", desc: "PRBS9 bits of 10 BERT frames with frame 5 missing, so the sequence jumps by 197 bits. About half the bits after the jump are errors; the count reaches 25, synchronization starts anew and finds the new position, and nothing after that is wrong: 25 errors (spec 2.2.0 G.2.3).", n: 11 * 197, drop: true, want: 25, resyncs: 1},
	} {
		sd := int64(9800 + i)
		r := rand.New(rand.NewSource(sd))
		p := m17.NewPRBS9()
		p.Bits(c.skip)
		rx := p.Bits(c.n)
		if c.drop {
			rx = append(m17.Clone(rx[:5*197]), rx[6*197:]...)
		}
		pos := c.at
		if c.errs > 0 {
			pos = isolatedErrors(r, len(rx)-100, c.errs)
			for k := range pos {
				pos[k] += 100
			}
		}
		for _, k := range pos {
			rx[k] ^= 1
		}
		res := m17.BERTReceive(rx)
		if !res.Synced || res.Errors != c.want || res.Resyncs != c.resyncs || res.SyncBit >= 100 {
			log.Fatalf("bert %s: %+v", c.id, res)
		}
		v := &vector.Vector{
			ID: "robust/bert-receive/" + c.id, Layer: 4, Mode: "decode", Op: "bert_receive",
			SpecSections: secs,
			Description:  c.desc,
			Tags:         []string{"bert", "prbs9"},
			Inputs:       map[string]any{"bits": bits(rx)},
			Seed:         seed(sd),
			Annotations: map[string]any{"error_positions": fmt.Sprint(pos),
				"generator_result": map[string]any{"sync_bit": res.SyncBit, "bits_counted": res.BitsCounted, "errors": res.Errors, "resyncs": res.Resyncs},
				"note":             "Only sync and the error count are compared. When sync is reached and so how many bits are counted depends on the receiver's starting LFSR state, which the spec leaves open."},
			Expected:           map[string]any{"synced": true, "errors": c.want},
			Stages:             []string{"synced", "errors"},
			Required:           []string{"synced", "errors"},
			DecoderExpectation: "exact",
		}
		g.add(v)
	}
}
