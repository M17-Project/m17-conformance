package main

import (
	"fmt"
	"log"
	"math"
	"math/rand"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

type lsfCase struct {
	id, desc string
	dst      string // callsign, or "" with dstAddr
	dstAddr  uint64
	src      string
	typ      m17.Type
	meta     [14]byte
	metaDesc string
	tags     []string
	sections []string
}

func addr(cs string) uint64 {
	a, err := m17.EncodeCallsign(cs)
	if err != nil {
		log.Fatal(err)
	}
	return a
}

// textMeta builds a single-block Text Data META field (control byte 0x11,
// 13 bytes of text padded with spaces). Spec 2.2.0 §3.1.3 "Text Data".
func textMeta(s string) (m [14]byte) {
	m[0] = 0x11
	for i := 1; i < 14; i++ {
		m[i] = ' '
	}
	copy(m[1:], s)
	return
}

// gnssMeta builds a GNSS Position Data META field. Spec 2.2.0 §3.1.3 "GNSS Data".
func gnssMeta(source, station, validity, radius uint8, bearing uint16, lat, lon, alt, speed float64) (m [14]byte) {
	m[0] = source<<4 | station&0xF
	m[1] = validity<<4 | (radius&7)<<1 | byte(bearing>>8)&1
	m[2] = byte(bearing)
	put24 := func(off int, v int32) {
		u := uint32(v) & 0xFFFFFF
		m[off], m[off+1], m[off+2] = byte(u>>16), byte(u>>8), byte(u)
	}
	put24(3, int32(math.Round(lat/90*8388607)))
	put24(6, int32(math.Round(lon/180*8388607)))
	a := uint16(math.Round((alt + 500) / 0.5))
	m[9], m[10] = byte(a>>8), byte(a)
	sp := uint16(math.Round(speed/0.5)) & 0xFFF
	m[11] = byte(sp >> 4)
	m[12] = byte(sp&0xF) << 4
	return
}

// extCallsignMeta builds Extended Callsign Data. Spec 2.2.0 §3.1.3.
func extCallsignMeta(cs1, cs2 string) (m [14]byte) {
	copy(m[0:6], m17.AddressBytes(addr(cs1)))
	if cs2 != "" {
		copy(m[6:12], m17.AddressBytes(addr(cs2)))
	}
	return
}

func nonceMeta(ts uint32, s int64) (m [14]byte) {
	m[0], m[1], m[2], m[3] = byte(ts>>24), byte(ts>>16), byte(ts>>8), byte(ts)
	r := rand.New(rand.NewSource(s))
	for i := 4; i < 14; i++ {
		m[i] = byte(r.Intn(256))
	}
	return
}

func lsfCases() []lsfCase {
	voice := m17.Type{Stream: true, DataType: 2}
	with := func(t m17.Type, f func(*m17.Type)) m17.Type { f(&t); return t }
	return []lsfCase{
		{id: "voice-basic", desc: "Voice stream, no encryption, CAN 0, META all zero.",
			dst: "M17-M17 C", src: "N0CALL", typ: voice, tags: []string{"voice", "stream"}},
		{id: "voice-can15", desc: "Voice stream with Channel Access Number 15.",
			dst: "ECHO", src: "N0CALL", typ: with(voice, func(t *m17.Type) { t.CAN = 15 }), tags: []string{"voice", "can"}},
		{id: "voice-can7", desc: "Voice stream with CAN 7 (CAN straddles the TYPE byte boundary).",
			dst: "ECHO", src: "N0CALL", typ: with(voice, func(t *m17.Type) { t.CAN = 7 }), tags: []string{"voice", "can"}},
		{id: "voice-data", desc: "Voice+Data stream (Data Type 11).",
			dst: "N0CALL", src: "N1CALL/P", typ: m17.Type{Stream: true, DataType: 3}, tags: []string{"voice-data", "stream"}},
		{id: "data-stream", desc: "Data stream (Data Type 01).",
			dst: "N0CALL", src: "N1CALL", typ: m17.Type{Stream: true, DataType: 1}, tags: []string{"data", "stream"}},
		{id: "packet-basic", desc: "Packet mode LSF, CAN 0, META all zero.",
			dst: "N0CALL", src: "N1CALL", typ: m17.Type{}, tags: []string{"packet"}},
		{id: "packet-can15-text", desc: "Packet mode LSF with CAN 15 and Text Data META (allowed in Packet Mode since spec 2.1.1).",
			dst: "N0CALL", src: "N1CALL", typ: m17.Type{CAN: 15}, meta: textMeta("HELLO"), metaDesc: `Text Data, control 0x11, "HELLO" padded with spaces`,
			tags: []string{"packet", "meta", "meta-text", "can"}, sections: []string{secMeta}},
		{id: "voice-meta-text", desc: "Voice stream with Text Data META.",
			dst: "M17-M17 C", src: "N0CALL", typ: voice, meta: textMeta("CQ CQ DE N0CA"), metaDesc: `Text Data, control 0x11, "CQ CQ DE N0CA"`,
			tags: []string{"voice", "meta", "meta-text"}, sections: []string{secMeta}},
		{id: "voice-meta-gnss", desc: "Voice stream with GNSS Position Data META.",
			dst: "M17-M17 C", src: "N0CALL", typ: with(voice, func(t *m17.Type) { t.EncSubtype = 1 }),
			meta:     gnssMeta(0, 1, 0xF, 3, 90, 42.5, -71.25, 100, 50),
			metaDesc: "GNSS: source 0 (M17 client), station 1 (mobile), all valid, radius code 3 (8 m), bearing 90, lat 42.5, lon -71.25, alt 100 m, speed 50 km/h",
			tags:     []string{"voice", "meta", "meta-gnss"}, sections: []string{secMeta}},
		{id: "voice-meta-extcall", desc: "Voice stream with Extended Callsign Data META (reflector traffic: originator and reflector).",
			dst: "N0CALL", src: "N1RPT", typ: with(voice, func(t *m17.Type) { t.EncSubtype = 2 }),
			meta: extCallsignMeta("N2ORIG", "M17-M17"), metaDesc: "Extended callsign: field 1 N2ORIG, field 2 M17-M17",
			tags: []string{"voice", "meta", "meta-extcall"}, sections: []string{secMeta}},
		{id: "voice-scrambler-8", desc: "Voice stream, scrambler encryption, 8-bit key (subtype 00). META zero.",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 1; t.EncSubtype = 0 }),
			tags: []string{"voice", "encryption", "scrambler"}, sections: []string{secEnc}},
		{id: "voice-scrambler-16", desc: "Voice stream, scrambler encryption, 16-bit key (subtype 01).",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 1; t.EncSubtype = 1 }),
			tags: []string{"voice", "encryption", "scrambler"}, sections: []string{secEnc}},
		{id: "voice-scrambler-24", desc: "Voice stream, scrambler encryption, 24-bit key (subtype 10).",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 1; t.EncSubtype = 2 }),
			tags: []string{"voice", "encryption", "scrambler"}, sections: []string{secEnc}},
		{id: "voice-aes-128", desc: "Voice stream, AES-128 (subtype 00), with a nonce in META.",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 2; t.EncSubtype = 0 }),
			meta: nonceMeta(217123200, 7001), metaDesc: "AES nonce: timestamp 217123200 (2026-11-18T00:00:00Z) then 80 fixed pseudo-random bits",
			tags: []string{"voice", "encryption", "aes"}, sections: []string{secEnc}},
		{id: "voice-aes-192", desc: "Voice stream, AES-192 (subtype 01), with a nonce in META.",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 2; t.EncSubtype = 1 }),
			meta: nonceMeta(217123201, 7002), metaDesc: "AES nonce",
			tags: []string{"voice", "encryption", "aes"}, sections: []string{secEnc}},
		{id: "voice-aes-256", desc: "Voice stream, AES-256 (subtype 10), with a nonce in META.",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.EncType = 2; t.EncSubtype = 2 }),
			meta: nonceMeta(217123202, 7003), metaDesc: "AES nonce",
			tags: []string{"voice", "encryption", "aes"}, sections: []string{secEnc}},
		{id: "voice-signed", desc: "Voice stream with the Signed Stream bit set.",
			dst: "N0CALL", src: "N1CALL", typ: with(voice, func(t *m17.Type) { t.Signed = true }),
			tags: []string{"voice", "signed"}, sections: []string{secSig}},
		{id: "voice-all-type-bits", desc: "Voice+Data, AES-256, signed, CAN 15: every defined TYPE bit set except Packet/Stream reserved values.",
			dst: "N0CALL", src: "N1CALL", typ: m17.Type{Stream: true, DataType: 3, EncType: 2, EncSubtype: 2, CAN: 15, Signed: true},
			meta: nonceMeta(217123203, 7004), metaDesc: "AES nonce",
			tags: []string{"voice-data", "encryption", "aes", "signed", "can"}, sections: []string{secEnc, secSig}},
		{id: "voice-broadcast", desc: "Voice stream to the BROADCAST destination 0xFFFFFFFFFFFF.",
			dstAddr: m17.AddrBroadcast, src: "N0CALL", typ: voice, tags: []string{"voice", "broadcast"}, sections: []string{secAddrSpace}},
		{id: "packet-broadcast", desc: "Packet LSF to the BROADCAST destination.",
			dstAddr: m17.AddrBroadcast, src: "N0CALL", typ: m17.Type{}, tags: []string{"packet", "broadcast"}, sections: []string{secAddrSpace}},
	}
}

func (c lsfCase) lsd() m17.LSD {
	d := c.dstAddr
	if c.dst != "" {
		d = addr(c.dst)
	}
	return m17.LSD{Dst: d, Src: addr(c.src), Type: c.typ.Pack(), Meta: c.meta}
}

func typeAnnotation(t m17.Type) map[string]any {
	return map[string]any{
		"packet_stream":      map[bool]string{true: "1 (stream)", false: "0 (packet)"}[t.Stream],
		"data_type":          fmt.Sprintf("%02b", t.DataType),
		"encryption_type":    fmt.Sprintf("%02b", t.EncType),
		"encryption_subtype": fmt.Sprintf("%02b", t.EncSubtype),
		"can":                int(t.CAN),
		"signed_stream":      t.Signed,
	}
}

func (g *generator) layer2() {
	g.lsfFrames()
	g.streamFrames()
	g.preambleEOT()
	g.packetSpecifier()
	g.smsData()
	g.packetFrames()
	g.prbs9()
	g.bertFrames()
}

func (g *generator) lsfFrames() {
	for _, c := range lsfCases() {
		l := c.lsd()
		lsf := l.LSFBytes()
		crc := uint16(lsf[28])<<8 | uint16(lsf[29])
		s := m17.EncodeLSF(lsf)
		secs := append([]string{secLSD, secLSF, secCRC, secLSFFEC, secType, secConv, secPuncture, secInterleave, secRandomizer, secSync, secFrame}, c.sections...)
		ann := map[string]any{
			"dst":  map[bool]string{true: c.dst, false: fmt.Sprintf("0x%012X", c.dstAddr)}[c.dst != ""],
			"src":  c.src,
			"type": typeAnnotation(c.typ),
		}
		if c.metaDesc != "" {
			ann["meta"] = c.metaDesc
		}
		inputs := map[string]any{
			"dst":  vector.FromUint(l.Dst, 48),
			"src":  vector.FromUint(l.Src, 48),
			"type": vector.FromUint(uint64(l.Type), 16),
			"meta": vector.FromBytes(l.Meta[:]),
		}
		g.add(&vector.Vector{
			ID: "lsf/encode/" + c.id, Layer: 2, Mode: "encode", Op: "lsf_encode",
			SpecSections: secs,
			Description:  c.desc + " Fields to the 384-bit frame, with every intermediate stage.",
			Tags:         append([]string{"lsf"}, c.tags...),
			Inputs:       inputs,
			Expected: map[string]any{
				"crc":        vector.FromUint(uint64(crc), 16),
				"type1":      bits(s.Type1),
				"type2":      bits(s.Type2),
				"type3":      bits(s.Type3),
				"type4":      bits(s.Type4),
				"randomized": bits(s.Randomized),
				"frame":      bits(s.Frame),
				"symbols":    symbols(s.Frame),
			},
			Stages:      []string{"crc", "type1", "type2", "type3", "type4", "randomized", "frame", "symbols"},
			Required:    []string{"frame"},
			Annotations: ann,
		})
		d := m17.DecodeLSF(s.Frame)
		if !d.CRCOK || d.Distance != 0 {
			log.Fatalf("lsf %s: generator cannot decode its own frame", c.id)
		}
		g.add(&vector.Vector{
			ID: "lsf/decode/" + c.id, Layer: 2, Mode: "decode", Op: "lsf_decode",
			SpecSections: secs,
			Description:  c.desc + " Error-free 384-bit frame (sync burst included) back to fields.",
			Tags:         append([]string{"lsf"}, c.tags...),
			Inputs:       map[string]any{"frame": bits(s.Frame)},
			Expected: map[string]any{
				"type4":  bits(d.Type4),
				"type3":  bits(d.Type3),
				"type1":  bits(d.Type1),
				"dst":    inputs["dst"],
				"src":    inputs["src"],
				"type":   inputs["type"],
				"meta":   inputs["meta"],
				"crc":    vector.FromUint(uint64(crc), 16),
				"crc_ok": true,
			},
			Stages:             []string{"type4", "type3", "type1", "dst", "src", "type", "meta", "crc", "crc_ok"},
			Required:           []string{"dst", "src", "type", "meta", "crc_ok"},
			DecoderExpectation: "exact",
			Annotations:        ann,
		})
		// Every Layer 2 LSF is also a CRC vector (requirements, Layer 1 table).
		g.crcVector("lsf-"+c.id, "CRC over the 28-byte LSD of Layer 2 vector lsf/encode/"+c.id+".", lsf[:28], []string{"lsf"}, secLSF)
	}
	// A CRC over the whole LSF including its CRC is zero (§2.6).
	lsf := lsfCases()[0].lsd().LSFBytes()
	if m17.CRC16(lsf) != 0 {
		log.Fatal("LSF residue is not zero")
	}
	g.crcVector("lsf-residue-zero", "CRC over a whole 30-byte LSF, CRC included, is zero (spec 2.6).", lsf, []string{"lsf", "residue"}, secLSF)
}

type streamCase struct {
	id, desc string
	lsfCase  string
	cnt      int
	fn       uint16
	payload  string
}

func payloadBytes(name string) []byte {
	b := make([]byte, 16)
	for i := range b {
		switch name {
		case "zeros":
		case "ones":
			b[i] = 0xFF
		case "counting":
			b[i] = byte(i)
		default:
			log.Fatalf("unknown payload %s", name)
		}
	}
	return b
}

func (g *generator) streamFrames() {
	byID := map[string]lsfCase{}
	for _, c := range lsfCases() {
		byID[c.id] = c
	}
	var cases []streamCase
	payloads := []string{"counting", "zeros", "ones"}
	for cnt := 0; cnt < 6; cnt++ {
		cases = append(cases, streamCase{
			id: fmt.Sprintf("voice-basic-lich%d", cnt), lsfCase: "voice-basic", cnt: cnt, fn: uint16(cnt),
			payload: payloads[cnt%3],
			desc:    fmt.Sprintf("Superframe of LSF voice-basic: LICH chunk %d (LSF bits %d:%d), FN %d.", cnt, 40*cnt, 40*cnt+39, cnt),
		})
	}
	for cnt := 0; cnt < 6; cnt++ {
		cases = append(cases, streamCase{
			id: fmt.Sprintf("voice-meta-gnss-lich%d", cnt), lsfCase: "voice-meta-gnss", cnt: cnt, fn: uint16(6 + cnt),
			payload: "counting",
			desc:    fmt.Sprintf("Second superframe, LSF voice-meta-gnss (non-zero META in chunks 2-5): LICH chunk %d, FN %d.", cnt, 6+cnt),
		})
	}
	cases = append(cases,
		streamCase{id: "fn-0000-zeros", lsfCase: "voice-basic", cnt: 0, fn: 0x0000, payload: "zeros", desc: "First frame, FN 0x0000, all-zero payload."},
		streamCase{id: "fn-0001-ones", lsfCase: "voice-basic", cnt: 1, fn: 0x0001, payload: "ones", desc: "FN 0x0001, all-ones payload."},
		streamCase{id: "fn-7fff", lsfCase: "voice-basic", cnt: 0x7FFF % 6, fn: 0x7FFF, payload: "counting", desc: "Largest frame number, 0x7FFF, before wrapping to 0."},
		streamCase{id: "fn-last-0005", lsfCase: "voice-basic", cnt: 5, fn: 0x8005, payload: "counting", desc: "Last frame of a stream: FN 5 with the end-of-stream bit (0x8005)."},
		streamCase{id: "fn-last-7fff", lsfCase: "voice-basic", cnt: 0x7FFF % 6, fn: 0xFFFF, payload: "ones", desc: "Last frame with FN 0x7FFF: FN field 0xFFFF."},
		streamCase{id: "can15-lich0", lsfCase: "voice-can15", cnt: 0, fn: 0, payload: "counting", desc: "LICH chunk 0 of LSF voice-can15."},
		streamCase{id: "can15-lich2", lsfCase: "voice-can15", cnt: 2, fn: 2, payload: "counting", desc: "LICH chunk 2 of LSF voice-can15 (contains TYPE)."},
	)
	for _, c := range cases {
		lc := byID[c.lsfCase]
		lsf := lc.lsd().LSFBytes()
		pl := payloadBytes(c.payload)
		s := m17.EncodeStreamFrame(lsf, c.cnt, c.fn, pl)
		secs := []string{secStream, secGolay, secConv, secPuncture, secInterleave, secRandomizer, secSync, secFrame}
		ann := map[string]any{"lsf_vector": "lsf/encode/" + c.lsfCase, "payload": c.payload,
			"end_of_stream": c.fn&0x8000 != 0, "frame_number": int(c.fn & 0x7FFF)}
		g.add(&vector.Vector{
			ID: "stream/encode/" + c.id, Layer: 2, Mode: "encode", Op: "stream_encode",
			SpecSections: secs,
			Description:  c.desc + " Inputs to the 384-bit frame, with every intermediate stage.",
			Tags:         []string{"stream"},
			Inputs: map[string]any{
				"lsf":      vector.FromBytes(lsf),
				"lich_cnt": c.cnt,
				"fn":       vector.FromUint(uint64(c.fn), 16),
				"payload":  vector.FromBytes(pl),
			},
			Expected: map[string]any{
				"lich":         bits(s.LICH),
				"lich_encoded": bits(s.LICHEncoded),
				"type1":        bits(s.Type1),
				"type2":        bits(s.Type2),
				"type3":        bits(s.Type3),
				"combined":     bits(s.Combined),
				"type4":        bits(s.Type4),
				"randomized":   bits(s.Randomized),
				"frame":        bits(s.Frame),
				"symbols":      symbols(s.Frame),
			},
			Stages:      []string{"lich", "lich_encoded", "type1", "type2", "type3", "combined", "type4", "randomized", "frame", "symbols"},
			Required:    []string{"frame"},
			Annotations: ann,
		})
		d := m17.DecodeStreamFrame(s.Frame)
		if !d.LICHOK || d.Distance != 0 || d.FN != c.fn || d.LICHCnt != c.cnt {
			log.Fatalf("stream %s: generator cannot decode its own frame", c.id)
		}
		g.add(&vector.Vector{
			ID: "stream/decode/" + c.id, Layer: 2, Mode: "decode", Op: "stream_decode",
			SpecSections: secs,
			Description:  c.desc + " Error-free 384-bit frame (sync burst included) back to LICH and contents.",
			Tags:         []string{"stream"},
			Inputs:       map[string]any{"frame": bits(s.Frame)},
			Expected: map[string]any{
				"type4":      bits(d.Type4),
				"combined":   bits(d.Combined),
				"lich":       bits(d.LICH),
				"lich_cnt":   c.cnt,
				"lich_chunk": vector.FromBytes(lsf[5*c.cnt : 5*c.cnt+5]),
				"type1":      bits(d.Type1),
				"fn":         vector.FromUint(uint64(c.fn), 16),
				"payload":    vector.FromBytes(pl),
			},
			Stages:             []string{"type4", "combined", "lich", "lich_cnt", "lich_chunk", "type1", "fn", "payload"},
			Required:           []string{"lich_cnt", "lich_chunk", "fn", "payload"},
			DecoderExpectation: "exact",
			Annotations:        ann,
		})
	}
}

func (g *generator) preambleEOT() {
	for _, p := range []struct {
		kind string
		sync uint16
	}{{"lsf", m17.SyncLSF}, {"bert", m17.SyncBERT}} {
		g.add(&vector.Vector{
			ID: "preamble/" + p.kind, Layer: 2, Mode: "encode", Op: "preamble",
			SpecSections: []string{secPreamble, secSync},
			Description:  fmt.Sprintf("192-symbol preamble that precedes the %s sync burst; its last symbol is opposite the first sync symbol.", p.kind),
			Tags:         []string{"preamble"},
			Inputs:       map[string]any{"next_sync": p.kind},
			Expected:     map[string]any{"symbols": m17.Preamble(p.sync)},
			Stages:       []string{"symbols"}, Required: []string{"symbols"},
		})
	}
	eot := m17.EOTBits()
	g.add(&vector.Vector{
		ID: "eot/marker", Layer: 2, Mode: "encode", Op: "eot",
		SpecSections: []string{secEOT},
		Description:  "End of Transmission marker: 0x555D repeated to 384 bits (192 symbols).",
		Tags:         []string{"eot"},
		Inputs:       map[string]any{},
		Expected:     map[string]any{"bits": bits(eot), "symbols": symbols(eot)},
		Stages:       []string{"bits", "symbols"}, Required: []string{"symbols"},
	})
}
