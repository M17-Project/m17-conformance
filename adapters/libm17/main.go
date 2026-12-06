// SPDX-License-Identifier: GPL-2.0-or-later
//
// Command adapter-libm17 is the m17-conformance adapter for libm17
// (github.com/M17-Project/libm17). It links libm17, so it is licensed
// GPL-2.0-or-later (see LICENSE in this directory). Nothing outside this
// directory links it; the harness only starts it as a separate program.
//
// It was written from libm17's README and its public header m17.h only
// (see PROVENANCE.md). Data layouts the header does not state were worked
// out from round trips through the library itself.
//
// Protocol: as for adapters/go-m17 (README.md, "Writing an adapter").
// Where libm17 has no function for a step, the op is reported as
// unsupported rather than written here.
package main

/*
#cgo LDFLAGS: -lm17 -lm
#include <stdlib.h>
#include "m17.h"

// The callsign functions take uint8_t* before libm17 1.4 and char* from
// 1.4 on; casting through void* builds against both headers.
static int8_t adapter_encode_callsign(uint8_t out[6], const char *in) { return encode_callsign_bytes(out, (void *)in); }
static void adapter_decode_callsign(char *out, const uint8_t in[6]) { decode_callsign_bytes((void *)out, in); }

// Error values, documented in m17.h from libm17 1.4.4; earlier versions
// return the same values without naming them (FINDINGS-closed.md F-204).
#ifndef M17_GOLAY_UNCORRECTABLE
#define M17_GOLAY_UNCORRECTABLE ((uint16_t)0xFFFF)
#endif
#ifndef M17_LICH_CNT_INVALID
#define M17_LICH_CNT_INVALID ((uint8_t)0xFF)
#endif
// Functions, not static consts: gcc emits no symbol for an unused static
// const, so cgo cannot link to it (clang does).
static uint16_t adapter_golay_uncorrectable(void) { return M17_GOLAY_UNCORRECTABLE; }
static uint8_t adapter_lich_cnt_invalid(void) { return M17_LICH_CNT_INVALID; }
*/
import "C"

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

// commit is the libm17 commit this adapter was built against (set by the
// Makefile with -ldflags).
var commit = "unknown"

type request struct {
	Protocol int                        `json:"protocol"`
	ID       string                     `json:"id"`
	Op       string                     `json:"op"`
	Mode     string                     `json:"mode"`
	Inputs   map[string]json.RawMessage `json:"inputs"`
}

type response struct {
	Outputs     map[string]any `json:"outputs,omitempty"`
	Unsupported string         `json:"unsupported,omitempty"`
	Error       string         `json:"error,omitempty"`
}

type bitsJSON struct {
	Hex  string `json:"hex"`
	Bits int    `json:"bits"`
}

type unsupported string

func (u unsupported) Error() string { return string(u) }

func main() {
	info := flag.Bool("info", false, "print implementation name and version")
	flag.Parse()
	out := json.NewEncoder(os.Stdout)
	if *info {
		v := C.LIBM17_VERSION
		out.Encode(map[string]string{"implementation": "github.com/M17-Project/libm17", "version": v + "+" + commit})
		return
	}
	var req request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		out.Encode(response{Error: "bad request: " + err.Error()})
		return
	}
	res, err := handle(req)
	if u, ok := err.(unsupported); ok {
		out.Encode(response{Unsupported: string(u)})
		return
	}
	if err != nil {
		out.Encode(response{Error: err.Error()})
		return
	}
	out.Encode(response{Outputs: res})
}

// --- conversions ---------------------------------------------------------------

func inBits(req request, key string) ([]byte, error) {
	var b bitsJSON
	if err := json.Unmarshal(req.Inputs[key], &b); err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	raw, err := hex.DecodeString(b.Hex)
	if err != nil {
		return nil, err
	}
	return unpack(raw, b.Bits), nil
}

func inBytes(req request, key string) ([]byte, error) {
	b, err := inBits(req, key)
	return pack(b), err
}

func inInt(req request, key string) (int, error) {
	var v int
	err := json.Unmarshal(req.Inputs[key], &v)
	return v, err
}

func inBool(req request, key string) (bool, error) {
	var v bool
	err := json.Unmarshal(req.Inputs[key], &v)
	return v, err
}

func inString(req request, key string) (string, error) {
	var v string
	err := json.Unmarshal(req.Inputs[key], &v)
	return v, err
}

func pack(bits []byte) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		out[i/8] |= v << (7 - i%8)
	}
	return out
}

func unpack(b []byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b[i/8] >> (7 - i%8) & 1
	}
	return out
}

func bitsOut(bits []byte) bitsJSON {
	return bitsJSON{Hex: hex.EncodeToString(pack(bits)), Bits: len(bits)}
}

func bytesOut(b []byte) bitsJSON { return bitsJSON{Hex: hex.EncodeToString(b), Bits: 8 * len(b)} }

func uintOut(v uint64, n int) bitsJSON {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(v>>(n-1-i)) & 1
	}
	return bitsOut(b)
}

// cBits copies one-bit-per-element Go bits into a C uint8 array.
func cBits(b []byte) []C.uint8_t {
	out := make([]C.uint8_t, len(b))
	for i, v := range b {
		out[i] = C.uint8_t(v)
	}
	return out
}

func goBits(b []C.uint8_t) []byte {
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = byte(v) & 1
	}
	return out
}

func cBytes(b []byte) []C.uint8_t { return cBits(b) }

func goBytes(b []C.uint8_t) []byte {
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = byte(v)
	}
	return out
}

// soft converts hard bits to libm17's soft bits (0 or 0xFFFF).
func soft(b []byte) []C.uint16_t {
	out := make([]C.uint16_t, len(b))
	for i, v := range b {
		if v != 0 {
			out[i] = 0xFFFF
		}
	}
	return out
}

func hard(s []C.uint16_t) []byte {
	out := make([]byte, len(s))
	for i, v := range s {
		if v > 0x7FFF {
			out[i] = 1
		}
	}
	return out
}

func symsOut(f []C.float) []int {
	out := make([]int, len(f))
	for i, v := range f {
		out[i] = int(v)
	}
	return out
}

// symsToBits maps symbols to dibits with libm17's exported TX symbol map
// (symbol_map is indexed by dibit value).
func symsToBits(s []int) ([]byte, error) {
	sm := (*[4]C.int8_t)(unsafe.Pointer(&C.symbol_map[0]))
	var out []byte
	for _, v := range s {
		found := false
		for d := 0; d < 4; d++ {
			if int(sm[d]) == v {
				out = append(out, byte(d>>1), byte(d&1))
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("symbol %d not in symbol_map", v)
		}
	}
	return out, nil
}

func frameSyms(data []byte, typ C.frame_t, lsf *C.lsf_t, cnt int, fn uint16) []int {
	var f [192]C.float
	var dp *C.uint8_t
	cd := cBytes(data)
	if len(cd) > 0 {
		dp = &cd[0]
	}
	C.gen_frame(&f[0], dp, typ, lsf, C.uint8_t(cnt), C.uint16_t(fn))
	return symsOut(f[:])
}

func lsfFromBytes(b []byte) *C.lsf_t {
	var l C.lsf_t
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&l)), 30), b)
	return &l
}

func lsfBytes(l *C.lsf_t) []byte {
	return append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(l)), 30)...)
}

func punct(name string) ([]C.uint8_t, error) {
	switch name {
	case "P1":
		return unsafe.Slice(&C.puncture_pattern_1[0], 61), nil
	case "P2":
		return unsafe.Slice(&C.puncture_pattern_2[0], 12), nil
	case "P3":
		return unsafe.Slice(&C.puncture_pattern_3[0], 8), nil
	}
	return nil, fmt.Errorf("unknown pattern %q", name)
}

// payloadSyms converts a 384-bit frame to the 184 payload symbols the
// decoders take.
func payloadSyms(frame []byte) []C.float {
	sm := (*[4]C.int8_t)(unsafe.Pointer(&C.symbol_map[0]))
	out := make([]C.float, 184)
	for i := range out {
		d := frame[16+2*i]<<1 | frame[16+2*i+1]
		out[i] = C.float(sm[d])
	}
	return out
}

// --- ops -------------------------------------------------------------------------

func handle(req request) (map[string]any, error) {
	switch req.Op {
	case "crc16":
		d, err := inBytes(req, "data")
		if err != nil {
			return nil, err
		}
		var p *C.uint8_t
		cd := cBytes(d)
		if len(cd) > 0 {
			p = &cd[0]
		}
		return map[string]any{"crc": uintOut(uint64(C.CRC_M17(p, C.uint16_t(len(d)))), 16)}, nil

	case "callsign_encode":
		cs, err := inString(req, "callsign")
		if err != nil {
			return nil, err
		}
		s := C.CString(cs)
		defer C.free(unsafe.Pointer(s))
		var out [6]C.uint8_t
		if r := C.adapter_encode_callsign(&out[0], s); r != 0 {
			return map[string]any{"rejected": fmt.Sprintf("encode_callsign_bytes returned %d", int(r))}, nil
		}
		return map[string]any{"address": bytesOut(goBytes(out[:]))}, nil

	case "callsign_decode":
		a, err := inBytes(req, "address")
		if err != nil {
			return nil, err
		}
		var out [32]C.char
		ca := cBytes(a)
		C.adapter_decode_callsign(&out[0], &ca[0])
		cs := C.GoString(&out[0])
		// README: "@ALL" is broadcast, "#" starts the extended hash-address
		// space, and the zero address decodes into a null string.
		switch {
		case cs == "@ALL":
			return map[string]any{"category": "broadcast"}, nil
		case cs == "":
			return map[string]any{"category": "reserved"}, nil
		case strings.HasPrefix(cs, "#"):
			return map[string]any{"category": "extended", "library_text": cs}, nil
		}
		return map[string]any{"category": "standard", "callsign": cs}, nil

	case "golay24_encode":
		d, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		var v uint64
		for _, b := range d {
			v = v<<1 | uint64(b)
		}
		return map[string]any{"codeword": uintOut(uint64(C.golay24_encode(C.uint16_t(v))), 24)}, nil

	case "golay24_decode":
		cw, err := inBits(req, "codeword")
		if err != nil {
			return nil, err
		}
		s := soft(cw) // element 0 is the most significant bit
		// m17.h: the 12 data bits, or M17_GOLAY_UNCORRECTABLE.
		r := C.golay24_sdecode(&s[0])
		if r == C.adapter_golay_uncorrectable() {
			return map[string]any{"uncorrectable": true}, nil
		}
		return map[string]any{"data": uintOut(uint64(r), 12), "uncorrectable": false}, nil

	case "conv_encode":
		return nil, unsupported("libm17's encoders return punctured bits only")
	case "puncture":
		return nil, unsupported("libm17 punctures only inside its frame encoders")

	case "viterbi_decode":
		t3, err := inBits(req, "type3")
		if err != nil {
			return nil, err
		}
		name, _ := inString(req, "pattern")
		p, err := punct(name)
		if err != nil {
			return nil, err
		}
		n, err := inInt(req, "type1_bits")
		if err != nil {
			return nil, err
		}
		in := soft(t3)
		out := make([]C.uint8_t, 128)
		C.viterbi_decode_punctured(&out[0], &in[0], &p[0], C.uint16_t(len(in)), C.uint16_t(len(p)))
		// The decoded bytes start one byte into the buffer (seen for the LSF:
		// 32 bytes written, the 30 LSF bytes at 1..30).
		return map[string]any{"type1": bitsOut(unpack(goBytes(out[1:]), n))}, nil

	case "interleave", "deinterleave":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		key := "interleaved"
		if req.Op == "deinterleave" {
			key = "deinterleaved"
			in := soft(b)
			out := make([]C.uint16_t, 368)
			C.reorder_soft_bits(&out[0], &in[0])
			return map[string]any{key: bitsOut(hard(out))}, nil
		}
		in := cBits(b)
		out := make([]C.uint8_t, 368)
		C.reorder_bits(&out[0], &in[0])
		return map[string]any{key: bitsOut(goBits(out))}, nil

	case "randomize":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		in := cBits(b)
		C.randomize_bits(&in[0])
		return map[string]any{"randomized": bitsOut(goBits(in))}, nil

	case "derandomize":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		in := soft(b)
		C.randomize_soft_bits(&in[0])
		return map[string]any{"derandomized": bitsOut(hard(in))}, nil

	case "bits_to_symbols":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		sm := (*[4]C.int8_t)(unsafe.Pointer(&C.symbol_map[0]))
		var syms []int
		for i := 0; i+1 < len(b); i += 2 {
			syms = append(syms, int(sm[b[i]<<1|b[i+1]]))
		}
		return map[string]any{"symbols": syms}, nil

	case "symbols_to_bits":
		var syms []int
		if err := json.Unmarshal(req.Inputs["symbols"], &syms); err != nil {
			return nil, err
		}
		in := make([]C.float, 184)
		for i, s := range syms {
			in[i] = C.float(s)
		}
		out := make([]C.uint16_t, 368)
		C.slice_symbols(&out[0], &in[0])
		return map[string]any{"bits": bitsOut(hard(out[:2*len(syms)]))}, nil

	case "preamble":
		kind, _ := inString(req, "next_sync")
		typ := C.pream_t(C.PREAM_LSF)
		if kind == "bert" {
			typ = C.PREAM_BERT
		}
		var f [192]C.float
		var cnt C.uint32_t
		C.gen_preamble(&f[0], &cnt, typ)
		return map[string]any{"symbols": symsOut(f[:])}, nil

	case "eot":
		var f [192]C.float
		var cnt C.uint32_t
		C.gen_eot(&f[0], &cnt)
		return map[string]any{"symbols": symsOut(f[:])}, nil

	case "lsf_encode":
		return lsfEncode(req)
	case "lsf_decode":
		return lsfDecode(req)
	case "stream_encode":
		return streamEncode(req)
	case "stream_decode":
		return streamDecode(req)
	case "packet_frame_encode":
		return packetFrameEncode(req)
	case "packet_frame_decode":
		return packetFrameDecode(req)
	case "bert_frame_encode":
		return bertFrameEncode(req)

	case "data_type_specifier", "sms_encode", "packet_encode", "packet_decode":
		return nil, unsupported("libm17 has no packet assembly; it encodes and decodes single packet frames")
	case "prbs9", "bert_encode", "bert_receive":
		return nil, unsupported("libm17's public header has no PRBS9 generator or BERT receiver")
	case "bert_frame_decode":
		return nil, unsupported("libm17's public header has no BERT frame decoder")
	case "tx_encode", "tx_decode":
		return nil, unsupported("libm17 encodes and decodes frames; whole transmissions are assembled by applications")
	}
	return nil, unsupported("op " + req.Op + " not implemented by this adapter")
}

func lsfEncode(req request) (map[string]any, error) {
	var b []byte
	for _, k := range []string{"dst", "src", "type", "meta"} {
		v, err := inBytes(req, k)
		if err != nil {
			return nil, err
		}
		b = append(b, v...)
	}
	l := lsfFromBytes(append(b, 0, 0))
	crc := uint16(C.LSF_CRC(l))
	l.crc[0], l.crc[1] = C.uint8_t(crc>>8), C.uint8_t(crc)
	var t3 [368]C.uint8_t
	C.conv_encode_LSF(&t3[0], l)
	var t4 [368]C.uint8_t
	C.reorder_bits(&t4[0], &t3[0])
	rnd := t4
	C.randomize_bits(&rnd[0])
	syms := frameSyms(nil, C.FRAME_LSF, l, 0, 0)
	frame, err := symsToBits(syms)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"crc":        uintOut(uint64(crc), 16),
		"type1":      bitsOut(unpack(lsfBytes(l), 240)),
		"type3":      bitsOut(goBits(t3[:])),
		"type4":      bitsOut(goBits(t4[:])),
		"randomized": bitsOut(goBits(rnd[:])),
		"frame":      bitsOut(frame),
		"symbols":    syms,
	}, nil
}

func lsfDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	ps := payloadSyms(frame)
	var l C.lsf_t
	C.decode_LSF(&l, &ps[0])
	b := lsfBytes(&l)
	crc := uint16(C.LSF_CRC(&l))
	return map[string]any{
		"type1":  bytesOut(b),
		"dst":    bytesOut(b[0:6]),
		"src":    bytesOut(b[6:12]),
		"type":   bytesOut(b[12:14]),
		"meta":   bytesOut(b[14:28]),
		"crc":    bytesOut(b[28:30]),
		"crc_ok": crc == uint16(b[28])<<8|uint16(b[29]),
	}, nil
}

func streamEncode(req request) (map[string]any, error) {
	lb, err := inBytes(req, "lsf")
	if err != nil {
		return nil, err
	}
	cnt, err := inInt(req, "lich_cnt")
	if err != nil {
		return nil, err
	}
	fnb, err := inBytes(req, "fn")
	if err != nil {
		return nil, err
	}
	fn := uint16(fnb[0])<<8 | uint16(fnb[1])
	pl, err := inBytes(req, "payload")
	if err != nil {
		return nil, err
	}
	l := lsfFromBytes(lb)
	var lich [6]C.uint8_t
	C.extract_LICH(&lich[0], C.uint8_t(cnt), l)
	var enc [12]C.uint8_t
	C.encode_LICH(&enc[0], &lich[0])
	var t3 [272]C.uint8_t
	cp := cBytes(pl)
	C.conv_encode_stream_frame(&t3[0], &cp[0], C.uint16_t(fn))
	combined := append(unpack(goBytes(enc[:]), 96), goBits(t3[:])...)
	cc := cBits(combined)
	var t4 [368]C.uint8_t
	C.reorder_bits(&t4[0], &cc[0])
	rnd := t4
	C.randomize_bits(&rnd[0])
	syms := frameSyms(pl, C.FRAME_STR, l, cnt, fn)
	frame, err := symsToBits(syms)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"lich":         bytesOut(goBytes(lich[:])),
		"lich_encoded": bytesOut(goBytes(enc[:])),
		"type3":        bitsOut(goBits(t3[:])),
		"combined":     bitsOut(combined),
		"type4":        bitsOut(goBits(t4[:])),
		"randomized":   bitsOut(goBits(rnd[:])),
		"frame":        bitsOut(frame),
		"symbols":      syms,
	}, nil
}

func streamDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	ps := payloadSyms(frame)
	var data [16]C.uint8_t
	var lich [16]C.uint8_t // the header says lich[5]; room to spare
	var fn C.uint16_t
	var cnt C.uint8_t
	C.decode_str_frame(&data[0], &lich[0], &fn, &cnt, &ps[0])
	out := map[string]any{
		"fn":      uintOut(uint64(fn), 16),
		"payload": bytesOut(goBytes(data[:])),
	}
	// m17.h: lich_cnt is M17_LICH_CNT_INVALID if the LICH could not be
	// decoded; "discard the LICH chunk unless *lich_cnt is 0..5".
	if cnt == C.adapter_lich_cnt_invalid() || cnt > 5 {
		out["lich_ok"] = false
	} else {
		out["lich_ok"] = true
		out["lich_cnt"] = int(cnt)
		out["lich_chunk"] = bytesOut(goBytes(lich[:5]))
	}
	return out, nil
}

// packetContents builds the 26 bytes gen_frame and conv_encode_packet_frame
// take for a packet frame: 25 data bytes, then EOF (bit 7) and the 5-bit
// counter (bits 6..2), as the spec's Packet Layout table gives them.
func packetContents(req request) ([]byte, error) {
	chunk, err := inBytes(req, "chunk")
	if err != nil {
		return nil, err
	}
	eof, err := inBool(req, "eof")
	if err != nil {
		return nil, err
	}
	n, err := inInt(req, "counter")
	if err != nil {
		return nil, err
	}
	m := byte(n&0x1F) << 2
	if eof {
		m |= 0x80
	}
	return append(chunk, m), nil
}

func packetFrameEncode(req request) (map[string]any, error) {
	in, err := packetContents(req)
	if err != nil {
		return nil, err
	}
	ci := cBytes(in)
	var t3 [368]C.uint8_t
	C.conv_encode_packet_frame(&t3[0], &ci[0])
	var t4 [368]C.uint8_t
	C.reorder_bits(&t4[0], &t3[0])
	rnd := t4
	C.randomize_bits(&rnd[0])
	syms := frameSyms(in, C.FRAME_PKT, &C.lsf_t{}, 0, 0)
	frame, err := symsToBits(syms)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"type1":      bitsOut(unpack(in, 206)),
		"type3":      bitsOut(goBits(t3[:])),
		"type4":      bitsOut(goBits(t4[:])),
		"randomized": bitsOut(goBits(rnd[:])),
		"frame":      bitsOut(frame),
		"symbols":    syms,
	}, nil
}

func packetFrameDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	ps := payloadSyms(frame)
	var data [25]C.uint8_t
	var eof, fn C.uint8_t
	C.decode_pkt_frame(&data[0], &eof, &fn, &ps[0])
	return map[string]any{
		"chunk":   bytesOut(goBytes(data[:])),
		"eof":     eof != 0,
		"counter": int(fn),
	}, nil
}

func bertFrameEncode(req request) (map[string]any, error) {
	t1, err := inBits(req, "type1")
	if err != nil {
		return nil, err
	}
	in := pack(t1) // 197 bits in 25 bytes, MSB first
	ci := cBytes(in)
	var t3 [368]C.uint8_t
	C.conv_encode_bert_frame(&t3[0], &ci[0])
	var t4 [368]C.uint8_t
	C.reorder_bits(&t4[0], &t3[0])
	rnd := t4
	C.randomize_bits(&rnd[0])
	syms := frameSyms(in, C.FRAME_BERT, &C.lsf_t{}, 0, 0)
	frame, err := symsToBits(syms)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"type3":      bitsOut(goBits(t3[:])),
		"type4":      bitsOut(goBits(t4[:])),
		"randomized": bitsOut(goBits(rnd[:])),
		"frame":      bitsOut(frame),
		"symbols":    syms,
	}, nil
}
