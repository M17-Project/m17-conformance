package main

import (
	"fmt"
	"log"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

// Layer 3: complete transmissions as symbols (spec 2.2.0 §1.4).

func (g *generator) layer3() {
	g.voiceTransmissions()
	g.packetTransmissions()
	g.bertTransmission()
	g.lateEntry()
}

func lsfByID(id string) []byte {
	for _, c := range lsfCases() {
		if c.id == id {
			return c.lsd().LSFBytes()
		}
	}
	log.Fatalf("no LSF case %s", id)
	return nil
}

// streamPayloads returns n 16-byte payloads; payload i holds bytes 16i..16i+15
// of a counting sequence, so every frame differs.
func streamPayloads(n int) [][]byte {
	var out [][]byte
	for i := 0; i < n; i++ {
		out = append(out, counting(16, byte(16*i)))
	}
	return out
}

func bytesList(l [][]byte) []vector.Bits {
	out := make([]vector.Bits, len(l))
	for i, b := range l {
		out[i] = vector.FromBytes(b)
	}
	return out
}

func fnList(fns []uint16) []int {
	out := make([]int, len(fns))
	for i, f := range fns {
		out[i] = int(f)
	}
	return out
}

var txSecs = []string{secTx, secPreamble, secSync, secEOT, secDibit, secFrame}

func (g *generator) voiceTransmissions() {
	for _, c := range []struct {
		id, lsf, desc string
		n             int
	}{
		{"voice-1-frame", "voice-basic", "Voice transmission with a single stream frame, which is also the last (FN 0x8000).", 1},
		{"voice-12-frames", "voice-basic", "Voice transmission of 12 stream frames (two superframes); the last has FN 0x800B.", 12},
		{"voice-meta-gnss-7-frames", "voice-meta-gnss", "Voice transmission with GNSS META, 7 frames: the LICH counter wraps from 5 to 0.", 7},
	} {
		lsf := lsfByID(c.lsf)
		pl := streamPayloads(c.n)
		sym := m17.StreamTransmission(lsf, pl, 0)
		r, err := m17.DecodeTransmission(sym)
		if err != nil || !r.EOS || len(r.Payloads) != c.n {
			log.Fatalf("%s: does not decode: %v", c.id, err)
		}
		ann := map[string]any{"lsf_vector": "lsf/encode/" + c.lsf, "stream_frames": c.n, "symbols": len(sym),
			"structure": fmt.Sprintf("preamble (192), LSF (192), %d stream frames (192 each), EoT (192)", c.n)}
		secs := append([]string{secStreamMode, secStream, secSuperframe}, txSecs...)
		g.add(&vector.Vector{
			ID: "tx/encode/" + c.id, Layer: 3, Mode: "encode", Op: "tx_encode",
			SpecSections: secs,
			Description:  c.desc + " LSF and payloads to the complete symbol sequence. FN counts from 0; LICH_CNT from 0 modulo 6.",
			Tags:         []string{"tx", "stream", "voice"},
			Inputs:       map[string]any{"mode": "stream", "lsf": vector.FromBytes(lsf), "payloads": bytesList(pl)},
			Expected:     map[string]any{"symbols": sym},
			Stages:       []string{"symbols"}, Required: []string{"symbols"},
			Annotations: ann,
		})
		g.add(&vector.Vector{
			ID: "tx/decode/" + c.id, Layer: 3, Mode: "decode", Op: "tx_decode",
			SpecSections: secs,
			Description:  c.desc + " Symbols back to the LSF, frame numbers and payloads.",
			Tags:         []string{"tx", "stream", "voice"},
			Inputs:       map[string]any{"symbols": sym},
			Expected: map[string]any{
				"lsf": vector.FromBytes(r.LSF), "lsf_crc_ok": true,
				"fns": fnList(r.FNs), "payloads": bytesList(r.Payloads), "eos": true,
			},
			Stages:             []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
			Required:           []string{"lsf", "lsf_crc_ok", "fns", "payloads", "eos"},
			DecoderExpectation: "exact",
			Annotations:        ann,
		})
	}
}

func (g *generator) packetTransmissions() {
	lsf := lsfByID("packet-basic")
	var cases []packetCase
	for _, c := range packetCases() {
		switch c.id {
		case "sms-one-char", "sms-typical", "sms-utf8", "sms-max-length", "raw-24":
			cases = append(cases, c)
		}
	}
	for _, c := range cases {
		sym, err := m17.PacketTransmission(lsf, c.data)
		if err != nil {
			log.Fatal(err)
		}
		r, err := m17.DecodeTransmission(sym)
		if err != nil || !r.PacketCRCOK {
			log.Fatalf("%s: does not decode: %v", c.id, err)
		}
		nf := len(r.PacketFrames)
		ann := map[string]any{"lsf_vector": "lsf/encode/packet-basic", "packet_vector": "packet/encode/" + c.id,
			"packet_frames": nf, "symbols": len(sym),
			"structure": fmt.Sprintf("preamble (192), LSF (192), %d packet frames (192 each), EoT (192)", nf)}
		secs := append([]string{secPacketMode, secPacket, secPacketSF, secPacketData}, txSecs...)
		tags := append([]string{"tx", "packet"}, c.tags...)
		g.add(&vector.Vector{
			ID: "tx/encode/packet-" + c.id, Layer: 3, Mode: "encode", Op: "tx_encode",
			SpecSections: secs,
			Description:  "Packet transmission. " + c.desc + " LSF and Application Packet Data to the complete symbol sequence.",
			Tags:         tags,
			Inputs:       map[string]any{"mode": "packet", "lsf": vector.FromBytes(lsf), "data": vector.FromBytes(c.data)},
			Expected:     map[string]any{"symbols": sym},
			Stages:       []string{"symbols"}, Required: []string{"symbols"},
			Annotations: ann,
		})
		g.add(&vector.Vector{
			ID: "tx/decode/packet-" + c.id, Layer: 3, Mode: "decode", Op: "tx_decode",
			SpecSections: secs,
			Description:  "Packet transmission. " + c.desc + " Symbols back to the LSF and the Application Packet Data.",
			Tags:         tags,
			Inputs:       map[string]any{"symbols": sym},
			Expected: map[string]any{
				"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true,
				"packet_complete": true, "packet_crc_ok": true, "packet_data": vector.FromBytes(c.data),
			},
			Stages:             []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
			Required:           []string{"lsf", "lsf_crc_ok", "packet_complete", "packet_crc_ok", "packet_data"},
			DecoderExpectation: "exact",
			Annotations:        ann,
		})
	}
}

func (g *generator) bertTransmission() {
	sym := m17.BERTTransmission(4)
	r, err := m17.DecodeTransmission(sym)
	if err != nil || len(r.BERT) != 4 {
		log.Fatal("BERT transmission does not decode")
	}
	secs := append([]string{secBERTMode, secBERT, secPRBS}, txSecs...)
	ann := map[string]any{"note": prbsInitNote, "structure": "BERT preamble (-3, +3 ...; 192), 4 BERT frames (192 each), EoT (192); no LSF"}
	g.add(&vector.Vector{
		ID: "tx/encode/bert-4-frames", Layer: 3, Mode: "encode", Op: "tx_encode",
		SpecSections: secs,
		Description:  "BERT transmission of 4 frames from a PRBS9 in its initial state.",
		Tags:         []string{"tx", "bert", "prbs9-init"},
		Inputs:       map[string]any{"mode": "bert", "frames": 4},
		Expected:     map[string]any{"symbols": sym},
		Stages:       []string{"symbols"}, Required: []string{"symbols"},
		Annotations: ann,
	})
	g.add(&vector.Vector{
		ID: "tx/decode/bert-4-frames", Layer: 3, Mode: "decode", Op: "tx_decode",
		SpecSections: secs,
		Description:  "BERT transmission of 4 frames back to each frame's 197 PRBS9 bits. Decoding does not depend on the PRBS9 initial state.",
		Tags:         []string{"tx", "bert"},
		Inputs:       map[string]any{"symbols": sym},
		Expected:     map[string]any{"bert_contents": bitsList(r.BERT)},
		Stages:       []string{"bert_contents"}, Required: []string{"bert_contents"},
		DecoderExpectation: "exact",
		Annotations:        map[string]any{"structure": ann["structure"]},
	})
}

// lateEntry: the receiver starts mid-stream and rebuilds the LSF from the
// LICH (spec 2.2.0 §2.8.1 "Link Information Channel", §2.8.2).
func (g *generator) lateEntry() {
	for _, c := range []struct {
		id, lsf string
		total   int
		start   int
	}{
		{"late-entry-lich2", "voice-meta-gnss", 14, 2},
		{"late-entry-lich5", "voice-meta-gnss", 14, 5},
		{"late-entry-lich0", "voice-basic", 14, 6},
	} {
		lsf := lsfByID(c.lsf)
		full := m17.StreamTransmission(lsf, streamPayloads(c.total), 0)
		sym := full[m17.FrameSymbols*(2+c.start):]
		r, err := m17.DecodeTransmission(sym)
		if err != nil || !r.LSFFromLICH || string(r.LSF) != string(lsf) {
			log.Fatalf("%s: LSF not rebuilt", c.id)
		}
		g.add(&vector.Vector{
			ID: "tx/decode/" + c.id, Layer: 3, Mode: "decode", Op: "tx_decode",
			SpecSections: append([]string{secStreamMode, secStream, secSuperframe}, txSecs...),
			Description: fmt.Sprintf("Late entry: the receiver misses the preamble, the LSF and the first %d stream frames, so it starts at LICH_CNT %d (FN %d). "+
				"It must rebuild the LSF from six LICH chunks; the sixth frame received (index 5) completes it.", c.start, c.start%6, c.start),
			Tags:   []string{"tx", "stream", "late-entry"},
			Inputs: map[string]any{"symbols": sym},
			Expected: map[string]any{
				"lsf": vector.FromBytes(lsf), "lsf_crc_ok": true, "lsf_complete_frame": r.LSFCompleteFrame,
			},
			Stages:             []string{"lsf", "lsf_crc_ok", "lsf_complete_frame"},
			Required:           []string{"lsf", "lsf_crc_ok", "lsf_complete_frame"},
			DecoderExpectation: "exact",
			Annotations: map[string]any{"lsf_vector": "lsf/encode/" + c.lsf, "frames_received": c.total - c.start,
				"note": "lsf_complete_frame counts stream frames received from 0. Payloads are not compared: a receiver may drop frames until it has the LSF."},
		})
	}
}
