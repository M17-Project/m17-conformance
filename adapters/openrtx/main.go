// SPDX-License-Identifier: GPL-3.0-or-later
//
// Command adapter-openrtx is the m17-conformance adapter for the M17 code
// in OpenRTX (github.com/OpenRTX/OpenRTX). It links OpenRTX sources, so it
// is licensed GPL-3.0-or-later (see LICENSE in this directory). Nothing
// outside this directory links it; the harness only starts it as a separate
// program.
//
// It was written from the OpenRTX M17 headers and core/crc.h at the pinned
// commit, and from the interface survey (PROVENANCE.md). shim.cpp wraps the
// OpenRTX classes; this file speaks the adapter protocol (README.md,
// "Writing an adapter"). Where OpenRTX has no entry point for a step, the
// op is reported as unsupported rather than written here.
package main

/*
#cgo CXXFLAGS: -std=c++14
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// commit is the OpenRTX commit this adapter was built against (set by the
// Makefile with -ldflags).
var commit = "unknown"

// scale converts the vectors' baseband, in Hz of deviation, to the s16
// samples the OpenRTX demodulator takes. Its headers state no input level;
// see README.md (OpenRTX adapter) for how the default was chosen.
var scale = flag.Float64("scale", defaultScale, "s16 units per Hz of deviation for baseband input")

// invert is passed to Demodulator::sample() as invertPhase.
var invert = flag.Bool("invert", false, "invert the baseband input (Demodulator invertPhase)")

const defaultScale = 4.0

// txFile is where OpenRTX's Modulator writes its samples on a PLATFORM_LINUX
// build (interface survey). The path is fixed, so the adapter holds txLock
// while it uses it: the harness runs vectors in parallel.
const (
	txFile = "/tmp/m17_output.raw"
	txLock = "/tmp/m17_output.raw.m17-conformance.lock"
)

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
		out.Encode(map[string]string{"implementation": "github.com/OpenRTX/OpenRTX", "version": commit})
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

func inBits(req request, key string) ([]byte, int, error) {
	var b bitsJSON
	if err := json.Unmarshal(req.Inputs[key], &b); err != nil {
		return nil, 0, fmt.Errorf("input %s: %w", key, err)
	}
	raw, err := hex.DecodeString(b.Hex)
	return raw, b.Bits, err
}

func inBytes(req request, key string, n int) ([]byte, error) {
	b, bits, err := inBits(req, key)
	if err != nil {
		return nil, err
	}
	if n >= 0 && bits != 8*n {
		return nil, fmt.Errorf("input %s: %d bits, want %d", key, bits, 8*n)
	}
	return b, nil
}

func inBitsList(req request, key string) ([][]byte, error) {
	var l []bitsJSON
	if err := json.Unmarshal(req.Inputs[key], &l); err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	out := make([][]byte, len(l))
	for i, b := range l {
		raw, err := hex.DecodeString(b.Hex)
		if err != nil {
			return nil, err
		}
		out[i] = raw
	}
	return out, nil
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

func bytesOut(b []byte) bitsJSON { return bitsJSON{Hex: hex.EncodeToString(b), Bits: 8 * len(b)} }

// bitsOut keeps the first n bits of b.
func bitsOut(b []byte, n int) bitsJSON {
	c := append([]byte(nil), b[:(n+7)/8]...)
	if n%8 != 0 {
		c[len(c)-1] &= byte(0xFF << (8 - n%8))
	}
	return bitsJSON{Hex: hex.EncodeToString(c), Bits: n}
}

func u16Out(v uint16) bitsJSON { return bytesOut([]byte{byte(v >> 8), byte(v)}) }

func cbuf(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

func symbols(frame []byte) []int {
	var s [192]C.int8_t
	C.ortx_symbols(cbuf(frame), &s[0])
	out := make([]int, 192)
	for i, v := range s {
		out[i] = int(v)
	}
	return out
}

// isBERT reports whether a transmission vector carries BERT frames.
// OpenRTX's FrameDecoder has no BERT frame type (FrameDecoder.hpp), so these
// are reported unsupported. Decode inputs are only symbols or samples, so the
// vector id is the only place that says what they carry.
func isBERT(req request) bool {
	if m, err := inString(req, "mode"); err == nil && m == "bert" {
		return true
	}
	return strings.Contains(req.ID, "/bert-")
}

const noBERT = "OpenRTX's FrameDecoder has no BERT frame type and FrameEncoder no BERT encoder"

// --- ops -------------------------------------------------------------------------

func handle(req request) (map[string]any, error) {
	switch req.Op {
	case "crc16":
		d, _, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		return map[string]any{"crc": u16Out(uint16(C.ortx_crc(cbuf(d), C.size_t(len(d)))))}, nil

	case "callsign_encode":
		cs, err := inString(req, "callsign")
		if err != nil {
			return nil, err
		}
		s := C.CString(cs)
		defer C.free(unsafe.Pointer(s))
		var a [6]byte
		C.ortx_callsign_encode(s, cbuf(a[:]))
		return map[string]any{"address": bytesOut(a[:])}, nil

	case "callsign_decode":
		a, err := inBytes(req, "address", 6)
		if err != nil {
			return nil, err
		}
		var out [32]C.char
		C.ortx_callsign_decode(cbuf(a), &out[0])
		return callsignOutputs(C.GoString(&out[0])), nil

	case "lsf_encode":
		var lsf []byte
		for _, k := range []struct {
			key string
			n   int
		}{{"dst", 6}, {"src", 6}, {"type", 2}, {"meta", 14}} {
			b, err := inBytes(req, k.key, k.n)
			if err != nil {
				return nil, err
			}
			lsf = append(lsf, b...)
		}
		frame := make([]byte, 48)
		full := make([]byte, 30)
		C.ortx_lsf_encode(cbuf(lsf), cbuf(frame), cbuf(full))
		return map[string]any{
			"crc":     bytesOut(full[28:]),
			"type1":   bytesOut(full),
			"frame":   bytesOut(frame),
			"symbols": symbols(frame),
		}, nil

	case "lsf_decode":
		f, err := inBytes(req, "frame", 48)
		if err != nil {
			return nil, err
		}
		r := rxFrames([][]byte{f})
		if r.last_type != C.ORTX_LINK_SETUP {
			return map[string]any{"crc_ok": false, "openrtx_frame_type": typeName(int(r.last_type))}, nil
		}
		l := C.GoBytes(unsafe.Pointer(&r.lsf[0]), 30)
		return map[string]any{
			"dst":    bytesOut(l[0:6]),
			"src":    bytesOut(l[6:12]),
			"type":   bytesOut(l[12:14]),
			"meta":   bytesOut(l[14:28]),
			"crc":    bytesOut(l[28:30]),
			"type1":  bytesOut(l),
			"crc_ok": r.lsf_ok != 0,
		}, nil

	case "stream_encode":
		lsf, err := inBytes(req, "lsf", 30)
		if err != nil {
			return nil, err
		}
		cnt, err := inInt(req, "lich_cnt")
		if err != nil {
			return nil, err
		}
		fnb, err := inBytes(req, "fn", 2)
		if err != nil {
			return nil, err
		}
		payload, err := inBytes(req, "payload", 16)
		if err != nil {
			return nil, err
		}
		fn := uint16(fnb[0])<<8 | uint16(fnb[1])
		lich, punct, comb, il, frame := make([]byte, 12), make([]byte, 34), make([]byte, 46), make([]byte, 46), make([]byte, 48)
		C.ortx_stream_encode(cbuf(lsf), C.int(cnt), C.uint16_t(fn), cbuf(payload),
			cbuf(lich), cbuf(punct), cbuf(comb), cbuf(il), cbuf(frame))
		return map[string]any{
			"lich_encoded": bytesOut(lich),
			"type3":        bytesOut(punct),
			"combined":     bytesOut(comb),
			"type4":        bytesOut(il),
			"randomized":   bytesOut(frame[2:]),
			"frame":        bytesOut(frame),
			"symbols":      symbols(frame),
		}, nil

	case "stream_decode":
		return nil, unsupported("OpenRTX decodes the LICH only inside FrameDecoder, to reassemble the LSF; it does not expose a frame's LICH (stream frames are checked through tx_decode)")

	case "packet_frame_encode":
		chunk, err := inBytes(req, "chunk", 25)
		if err != nil {
			return nil, err
		}
		eof, err := inBool(req, "eof")
		if err != nil {
			return nil, err
		}
		cnt, err := inInt(req, "counter")
		if err != nil {
			return nil, err
		}
		e := 0
		if eof {
			e = 1
		}
		frame := make([]byte, 48)
		C.ortx_packet_frame_encode(cbuf(chunk), C.int(e), C.int(cnt), cbuf(frame))
		return map[string]any{
			"randomized": bytesOut(frame[2:]),
			"frame":      bytesOut(frame),
			"symbols":    symbols(frame),
		}, nil

	case "packet_frame_decode":
		f, err := inBytes(req, "frame", 48)
		if err != nil {
			return nil, err
		}
		r := rxFrames([][]byte{f})
		if r.last_type != C.ORTX_PACKET {
			return map[string]any{"openrtx_frame_type": typeName(int(r.last_type))}, nil
		}
		return map[string]any{
			"chunk":   bytesOut(C.GoBytes(unsafe.Pointer(&r.chunk[0]), 25)),
			"eof":     r.chunk_eof != 0,
			"counter": int(r.chunk_counter),
		}, nil

	case "packet_encode":
		d, _, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		const max = 40
		frames := make([][48]byte, max)
		chunks := make([][26]byte, max)
		n := C.ortx_packet_encode(cbuf(d), C.size_t(len(d)),
			(*[48]C.uint8_t)(unsafe.Pointer(&frames[0])), (*[26]C.uint8_t)(unsafe.Pointer(&chunks[0])), max)
		if n < 0 {
			return map[string]any{"openrtx_rejected": "PacketFramer::init returned false"}, nil
		}
		var fo, co []bitsJSON
		for i := 0; i < int(n); i++ {
			fo = append(fo, bytesOut(frames[i][:]))
			co = append(co, bitsOut(chunks[i][:], 206))
		}
		return map[string]any{"frames": fo, "contents": co}, nil

	case "packet_decode":
		frames, err := inBitsList(req, "frames")
		if err != nil {
			return nil, err
		}
		r := rxFrames(frames)
		out := map[string]any{
			"complete":     r.packet_result == C.ORTX_PKT_COMPLETE || r.packet_result == C.ORTX_PKT_ERR_CRC,
			"crc_ok":       r.packet_result == C.ORTX_PKT_COMPLETE,
			"openrtx_last": pktName(int(r.packet_result)),
		}
		if r.packet_result == C.ORTX_PKT_COMPLETE {
			out["data"] = bytesOut(C.GoBytes(unsafe.Pointer(&r.packet[0]), C.int(r.packet_len)))
		}
		return out, nil

	case "sms_encode":
		text, err := inString(req, "text")
		if err != nil {
			return nil, err
		}
		s := C.CString(text)
		defer C.free(unsafe.Pointer(s))
		buf := make([]byte, len(text)+16)
		n := C.ortx_sms_format(s, C.size_t(len(text)), cbuf(buf), C.size_t(len(buf)))
		if n == 0 {
			return map[string]any{"openrtx_rejected": "smsPacket_format returned 0"}, nil
		}
		return map[string]any{"data": bytesOut(buf[:n])}, nil

	case "eot":
		frame := make([]byte, 48)
		C.ortx_eot(cbuf(frame))
		return map[string]any{"bits": bytesOut(frame), "symbols": symbols(frame)}, nil

	case "tx_decode":
		if isBERT(req) {
			return nil, unsupported(noBERT)
		}
		var syms []int
		if err := json.Unmarshal(req.Inputs["symbols"], &syms); err != nil {
			return nil, err
		}
		if len(syms)%192 != 0 {
			return nil, fmt.Errorf("%d symbols is not a whole number of frames", len(syms))
		}
		cs := make([]C.int8_t, len(syms))
		for i, s := range syms {
			cs[i] = C.int8_t(s)
		}
		var r C.ortx_rx_result
		C.ortx_rx_symbols(&cs[0], C.size_t(len(cs)), &r)
		return rxOutputs(&r), nil

	case "baseband_decode":
		if isBERT(req) {
			return nil, unsupported(noBERT)
		}
		return basebandDecode(req)

	case "baseband_encode":
		if isBERT(req) {
			return nil, unsupported(noBERT)
		}
		return basebandEncode(req)

	case "tx_encode", "preamble":
		return nil, unsupported("OpenRTX makes the preamble only as baseband, in Modulator::sendPreamble (transmissions are checked through baseband_encode)")
	case "bert_encode", "bert_frame_encode", "bert_frame_decode", "bert_receive":
		return nil, unsupported(noBERT)
	}
	return nil, unsupported("op " + req.Op + " not wrapped by this adapter")
}

// callsignOutputs maps the text Callsign gives for an address onto the
// vectors' categories. The header does not say how the special addresses
// read; round trips through Callsign show the broadcast address as "ALL"
// and the zero address as "INVALID", and Callsign("ALL") and
// Callsign("INVALID") encode to them. The same texts are also what the
// standard encodings of ALL and INVALID decode to (FINDINGS.md F-301), so
// this mapping reads those two callsigns as the special addresses.
func callsignOutputs(s string) map[string]any {
	out := map[string]any{"openrtx_text": s}
	switch s {
	case "ALL":
		out["category"] = "broadcast"
	case "INVALID":
		out["category"] = "reserved"
	default:
		out["category"] = "standard"
		out["callsign"] = s
	}
	return out
}

var typeNames = []string{"preamble", "link_setup", "stream", "packet", "eot", "unknown"}

func typeName(t int) string {
	if t >= 0 && t < len(typeNames) {
		return typeNames[t]
	}
	return "none"
}

var pktNames = []string{"in_progress", "complete", "err_crc", "err_overflow", "err_sequence", "err_invalid_frame", "none"}

func pktName(p int) string {
	if p >= 0 && p < len(pktNames) {
		return pktNames[p]
	}
	return "?"
}

func rxFrames(frames [][]byte) *C.ortx_rx_result {
	var r C.ortx_rx_result
	buf := make([]byte, 48*len(frames))
	for i, f := range frames {
		copy(buf[48*i:], f)
	}
	C.ortx_rx_frames((*[48]C.uint8_t)(unsafe.Pointer(cbuf(buf))), C.int(len(frames)), &r)
	return &r
}

// rxOutputs reports a received transmission in the keys tx_decode and
// baseband_decode vectors use.
func rxOutputs(r *C.ortx_rx_result) map[string]any {
	types := map[string]int{}
	for i, n := range r.types {
		if n > 0 {
			types[typeNames[i]] = int(n)
		}
	}
	out := map[string]any{
		"lsf_crc_ok":          r.lsf_ok != 0,
		"openrtx_frame_types": types,
	}
	if r.lsf_ok != 0 {
		out["lsf"] = bytesOut(C.GoBytes(unsafe.Pointer(&r.lsf[0]), 30))
	}
	if r.lsf_stream_frame >= 0 {
		out["lsf_complete_frame"] = int(r.lsf_stream_frame)
	}
	if r.nfn > 0 {
		fns := make([]int, int(r.nfn))
		payloads := make([]bitsJSON, int(r.nfn))
		eos := false
		for i := range fns {
			fns[i] = int(r.fns[i])
			eos = eos || r.fns[i]&0x8000 != 0
			payloads[i] = bytesOut(C.GoBytes(unsafe.Pointer(&r.payloads[i][0]), 16))
		}
		out["fns"] = fns
		out["payloads"] = payloads
		out["eos"] = eos
		if r.repeats > 0 {
			out["openrtx_repeated_stream_frames"] = int(r.repeats)
		}
	}
	if r.packet_frames > 0 {
		out["packet_complete"] = r.packet_result == C.ORTX_PKT_COMPLETE || r.packet_result == C.ORTX_PKT_ERR_CRC
		out["packet_crc_ok"] = r.packet_result == C.ORTX_PKT_COMPLETE
		out["openrtx_packet_result"] = pktName(int(r.packet_result))
		if r.packet_result == C.ORTX_PKT_COMPLETE {
			out["packet_data"] = bytesOut(C.GoBytes(unsafe.Pointer(&r.packet[0]), C.int(r.packet_len)))
		}
	}
	return out
}

// --- baseband --------------------------------------------------------------------

func basebandDecode(req request) (map[string]any, error) {
	rate, err := inInt(req, "sample_rate")
	if err != nil {
		return nil, err
	}
	if rate != 24000 {
		return nil, unsupported("OpenRTX's Demodulator takes 24 kHz only; resampling would add a step that is not OpenRTX's")
	}
	if u, _ := inString(req, "unit"); u != "hz" {
		return nil, fmt.Errorf("unit %q, want hz", u)
	}
	path, err := inString(req, "samples_file")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := make([]C.int16_t, len(b)/4)
	clipped := 0
	for i := range s {
		v := math.Round(float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))) * *scale)
		if v > math.MaxInt16 || v < math.MinInt16 {
			clipped++
			v = math.Max(math.MinInt16, math.Min(math.MaxInt16, v))
		}
		s[i] = C.int16_t(v)
	}
	var r C.ortx_rx_result
	inv := 0
	if *invert {
		inv = 1
	}
	C.ortx_rx_baseband(&s[0], C.size_t(len(s)), C.int(inv), &r)
	out := rxOutputs(&r)
	out["openrtx_locks"] = int(r.locks)
	out["openrtx_scale"] = *scale
	if clipped > 0 {
		out["openrtx_clipped"] = clipped
	}
	return out, nil
}

func basebandEncode(req request) (map[string]any, error) {
	path, err := inString(req, "output_file")
	if err != nil {
		return nil, err
	}
	lsf, err := inBytes(req, "lsf", 30)
	if err != nil {
		return nil, err
	}
	mode, err := inString(req, "mode")
	if err != nil {
		return nil, err
	}
	var run func() C.int
	switch mode {
	case "stream":
		payloads, err := inBitsList(req, "payloads")
		if err != nil {
			return nil, err
		}
		buf := make([]byte, 16*len(payloads))
		for i, p := range payloads {
			copy(buf[16*i:], p)
		}
		run = func() C.int {
			return C.ortx_tx_stream(cbuf(lsf), (*[16]C.uint8_t)(unsafe.Pointer(cbuf(buf))), C.int(len(payloads)))
		}
	case "packet":
		d, _, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		run = func() C.int { return C.ortx_tx_packet(cbuf(lsf), cbuf(d), C.size_t(len(d))) }
	default:
		return nil, unsupported("mode " + mode)
	}

	lock, err := os.OpenFile(txLock, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if err := os.Remove(txFile); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if run() != 0 {
		return nil, fmt.Errorf("Modulator::start() returned false")
	}
	raw, err := os.ReadFile(txFile)
	if err != nil {
		return nil, fmt.Errorf("reading the Modulator's output: %w", err)
	}
	os.Remove(txFile)

	// Native-endian int16 (interface survey) to little-endian float32, in
	// s16 units: OpenRTX states no deviation for its output.
	n := len(raw) / 2
	f := make([]byte, 4*n)
	for i := 0; i < n; i++ {
		v := int16(binary.NativeEndian.Uint16(raw[2*i:]))
		binary.LittleEndian.PutUint32(f[4*i:], math.Float32bits(float32(v)))
	}
	if err := os.WriteFile(path, f, 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"sample_rate": 48000, "unit": "s16", "samples": n}, nil
}
