// SPDX-License-Identifier: GPL-2.0-only
//
// Command adapter-mmdvmhost is the m17-conformance adapter for the M17 code
// in MMDVMHost (github.com/M17-Project/MMDVMHost). It links MMDVMHost
// sources, so it is licensed GPL-2.0-only (see LICENSE in this directory).
// Nothing outside this directory links it; the harness only starts it as a
// separate program.
//
// MMDVMHost is a Linux program. The adapter is built and run in the
// bookworm VM (investigations/mmdvmhost-adapter-plan.md); on the Mac,
// bin/adapter-mmdvmhost runs it there over ssh.
//
// It was written from MMDVMHost's README and the headers N1ADJ allowed
// (CLAUDE.md, PROVENANCE.md), and from black-box probes of the calls'
// data layouts. shim.cpp wraps the classes; this file speaks the adapter
// protocol (README.md, "Writing an adapter"). Where MMDVMHost has no public
// entry point for a step, the op is reported as unsupported.
//
// This first version covers the Layer 1 units. Frames, packets and whole
// transmissions go through CM17Control, which reports what it decodes only
// to the network; they wait for decision 3 in the plan.
package main

/*
#cgo CXXFLAGS: -std=c++17
#include <stdlib.h>
#include "shim.h"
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

// commit is the MMDVMHost commit this adapter was built against (set by the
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
		out.Encode(map[string]string{"implementation": "github.com/M17-Project/MMDVMHost", "version": commit})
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

func inInt(req request, key string) (int, error) {
	var v int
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

// uintBits renders the low n bits of v, MSB first.
func uintBits(v uint32, n int) bitsJSON {
	b := make([]byte, (n+7)/8)
	v <<= uint(8*len(b) - n)
	for i := len(b) - 1; i >= 0; i-- {
		b[i] = byte(v)
		v >>= 8
	}
	return bitsJSON{Hex: hex.EncodeToString(b), Bits: n}
}

// bitsUint reads n bits, MSB first.
func bitsUint(b []byte, n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		v = v<<1 | uint32(b[i/8]>>(7-uint(i%8))&1)
	}
	return v
}

func cbuf(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

// --- ops -------------------------------------------------------------------------

func handle(req request) (map[string]any, error) {
	switch req.Op {
	case "crc16":
		d, n, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		if n%8 != 0 {
			return nil, unsupported("CM17CRC works on whole bytes")
		}
		if n == 0 {
			// encodeCRC16(buf, nBytes) asserts nBytes > 2, i.e. at least one
			// data byte before the two CRC bytes (seen when probing).
			return nil, unsupported("CM17CRC::encodeCRC16 needs at least one data byte")
		}
		var crc [2]byte
		C.mh_crc16(cbuf(d), C.size_t(len(d)), cbuf(crc[:]))
		return map[string]any{"crc": bytesOut(crc[:])}, nil

	case "callsign_encode":
		cs, err := inString(req, "callsign")
		if err != nil {
			return nil, err
		}
		s := C.CString(cs)
		defer C.free(unsafe.Pointer(s))
		var a [6]byte
		C.mh_callsign_encode(s, cbuf(a[:]))
		return map[string]any{"address": bytesOut(a[:])}, nil

	case "callsign_decode":
		a, n, err := inBits(req, "address")
		if err != nil {
			return nil, err
		}
		if n != 48 {
			return nil, fmt.Errorf("address: %d bits, want 48", n)
		}
		var buf [64]C.char
		C.mh_callsign_decode(cbuf(a), &buf[0], C.size_t(len(buf)))
		return callsignOutputs(C.GoString(&buf[0])), nil

	case "golay24_encode":
		d, n, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		if n != 12 {
			return nil, fmt.Errorf("data: %d bits, want 12", n)
		}
		return map[string]any{"codeword": uintBits(uint32(C.mh_golay_encode(C.uint32_t(bitsUint(d, 12)))), 24)}, nil

	case "golay24_decode":
		cw, n, err := inBits(req, "codeword")
		if err != nil {
			return nil, err
		}
		if n != 24 {
			return nil, fmt.Errorf("codeword: %d bits, want 24", n)
		}
		var o C.uint32_t
		r := C.mh_golay_decode(C.uint32_t(bitsUint(cw, 24)), &o)
		// decode24128 returns a bool that its header does not describe.
		// Probing showed it is true only when the output is right, and false
		// for every 4-error word, so false is reported as uncorrectable. The
		// data it returns is reported either way.
		return map[string]any{
			"data":                  uintBits(uint32(o)&0xFFF, 12),
			"uncorrectable":         r == 0,
			"mmdvmhost_decode24128": r != 0,
		}, nil

	case "viterbi_decode":
		pat, err := inString(req, "pattern")
		if err != nil {
			return nil, err
		}
		nbits, err := inInt(req, "type1_bits")
		if err != nil {
			return nil, err
		}
		in, _, err := inBits(req, "type3")
		if err != nil {
			return nil, err
		}
		p := map[string]int{"P1": 1, "P2": 2, "P3": 3}[pat]
		want := map[int]int{1: 240, 2: 144, 3: 206}[p]
		if p == 0 || nbits != want {
			return nil, unsupported("CM17Convolution decodes only LSF (P1, 240 bits), stream (P2, 144) and packet (P3, 206) frames")
		}
		buf := make([]byte, 64)
		copy(buf, in)
		out := make([]byte, 64)
		m := C.mh_conv_decode(C.int(p), cbuf(buf), cbuf(out))
		return map[string]any{"type1": bitsOut(out, nbits), "mmdvmhost_metric": uint(m)}, nil

	case "conv_encode", "puncture":
		return nil, unsupported("CM17Convolution encodes only with puncturing included (encodeLinkSetup, encodeData, encodePacket); there is no unpunctured encoder or separate puncturer")
	case "interleave", "deinterleave", "randomize", "derandomize":
		return nil, unsupported("the interleaver and decorrelator are private members of CM17Control")
	case "bits_to_symbols", "symbols_to_bits", "baseband_encode", "baseband_decode":
		return nil, unsupported("MMDVMHost works on hard-bit frames from the modem; symbols and baseband are the modem's")
	case "prbs9", "bert_encode", "bert_frame_encode", "bert_frame_decode", "bert_receive":
		return nil, unsupported("MMDVMHost has no M17 BERT mode in its public classes")
	case "data_type_specifier", "sms_encode":
		return nil, unsupported("MMDVMHost has no public packet-building function")
	}
	if strings.HasPrefix(req.Op, "lsf_") || strings.HasPrefix(req.Op, "stream_") ||
		strings.HasPrefix(req.Op, "packet") || strings.HasPrefix(req.Op, "tx_") ||
		req.Op == "preamble" || req.Op == "eot" {
		return nil, unsupported("frames go through CM17Control, which reports decoded data only to the network; not wrapped yet (plan, decision 3)")
	}
	return nil, unsupported("op not supported by this adapter")
}

// callsignOutputs maps decodeCallsign's text to the vectors' categories.
// Probing showed "" for the zero address, "ALL" for broadcast, "Invalid"
// for 0xFFFFFFFFFFFE and text starting "#" for extended addresses.
// "Invalid" has lowercase letters, so no standard callsign decodes to it;
// "ALL" is also the text of the standard callsign ALL.
func callsignOutputs(s string) map[string]any {
	out := map[string]any{"mmdvmhost_text": s}
	switch {
	case s == "":
		out["category"] = "reserved"
	case s == "ALL":
		out["category"] = "broadcast"
	case s == "Invalid":
		out["category"] = "invalid"
	case strings.HasPrefix(s, "#"):
		out["category"] = "extended"
	default:
		out["category"] = "standard"
		out["callsign"] = s
	}
	return out
}
