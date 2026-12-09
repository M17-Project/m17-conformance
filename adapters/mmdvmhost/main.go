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
// Layer 1 goes to the unit classes. Layer 2 encoding goes through
// CM17Control with a real CM17Network: the adapter stands in for
// M17Gateway on localhost, sends MMDVMHost a network stream or packet, and
// takes the frames CM17Control queues for the modem. The network datagram
// layout was found by capturing what CM17Control sends for known input
// (PROVENANCE.md). Receiving cannot be run from the vectors: see the
// unsupported reasons below.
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
	"syscall"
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
	// MMDVMHost's logger writes to stdout. Keep the real stdout for the
	// response and send everything else written to fd 1 to stderr.
	stdout := os.Stdout
	if fd, err := syscall.Dup(1); err == nil {
		stdout = os.NewFile(uintptr(fd), "stdout")
		syscall.Dup3(2, 1, 0)
	}
	out := json.NewEncoder(stdout)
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
	switch req.Op {
	case "lsf_encode":
		return lsfEncode(req)
	case "stream_encode":
		return streamEncode(req)
	case "packet_encode":
		return packetEncode(req)
	case "lsf_decode":
		return nil, unsupported("CM17Control forwards an LSF to the network only with the stream frames or packet after it; a lone LSF frame gives no output")
	case "stream_decode":
		return nil, unsupported("a single stream frame gives no output: CM17Control forwards stream frames once it has the LSF, and does not report the LICH")
	case "packet_frame_decode", "packet_frame_encode":
		return nil, unsupported("CM17Control handles only whole packets: it forwards complete packets and splits them into frames itself")
	case "packet_decode":
		return nil, unsupported("these vectors give packet frames without an LSF, which CM17Control refuses (writeModem returns false)")
	case "tx_decode", "tx_encode", "preamble", "eot":
		return nil, unsupported("MMDVMHost works on 48-byte frames; symbols, sync detection, preamble and EoT symbols are the modem's")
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
		out["callsign"] = s // hash address text (spec 2.2.0 Appendix A.2)
	default:
		out["category"] = "standard"
		out["callsign"] = s
	}
	return out
}

// --- CM17Control: network to RF --------------------------------------------------

// Tags of CM17Control::readModem output (Defines.h).
const (
	tagHeader = 0x00
	tagData   = 0x01
	tagPacket = 0x05
)

type modemFrame struct {
	tag   byte
	frame []byte // 48 bytes: sync burst and payload
}

type session struct{ s *C.mh_session }

func openSession(callsign string, can int) (*session, error) {
	cs := C.CString(callsign)
	defer C.free(unsafe.Pointer(cs))
	s := C.mh_open(cs, C.uint(can))
	if s == nil {
		return nil, fmt.Errorf("could not open CM17Network on localhost")
	}
	return &session{s}, nil
}

func (s *session) close() { C.mh_close(s.s) }

func (s *session) send(d []byte) error {
	if C.mh_send_net(s.s, cbuf(d), C.size_t(len(d))) == 0 {
		return fmt.Errorf("sending to CM17Network failed")
	}
	return nil
}

// run clocks MMDVMHost for ms milliseconds and collects what it queues for
// the modem. readModem gives the tag, one more byte, then the frame.
func (s *session) run(ms int) []modemFrame {
	var out []modemFrame
	buf := make([]byte, 512)
	for t := 0; t < ms; t += 20 {
		C.mh_pump(s.s, 20)
		for {
			n := int(C.mh_read_modem(s.s, cbuf(buf)))
			if n == 0 {
				break
			}
			if debug {
				fmt.Fprintf(os.Stderr, "readModem %d: %x\n", n, buf[:n])
			}
			if n >= 50 {
				out = append(out, modemFrame{buf[0], append([]byte(nil), buf[2:50]...)})
			}
		}
	}
	return out
}

// Network datagrams. Their layout was found by capturing what CM17Control
// sends (PROVENANCE.md), and is that of the M17 Internet Interface (M17
// Protocol Specification Part II, draft, M17-Project/M17_inet), "Stream
// Mode Packets" and "Packet Mode IP Packet":
//
//	stream: "M17 ", 2-byte stream id, 28-byte LSD, FN, 16-byte payload,
//	        CRC16 over the first 52 bytes (MMDVMHost sends zero: F-606);
//	packet: "M17P", 30-byte LSF with CRC, packet data with its CRC.
func netStream(lsd []byte, fn uint16, payload []byte) []byte {
	d := []byte("M17 ")
	d = append(d, 0x12, 0x34)
	d = append(d, lsd[:28]...)
	d = append(d, byte(fn>>8), byte(fn))
	d = append(d, payload...)
	return append(d, crc16(d)...)
}

func netPacket(lsf, dataWithCRC []byte) []byte {
	d := []byte("M17P")
	d = append(d, lsf[:30]...)
	return append(d, dataWithCRC...)
}

func crc16(b []byte) []byte {
	var c [2]byte
	C.mh_crc16(cbuf(b), C.size_t(len(b)), cbuf(c[:]))
	return c[:]
}

// stationFor returns the text of a source address, which the adapter gives
// CM17Control as the station's own callsign: MMDVMHost transmits network
// streams with its own callsign as SRC (seen when probing).
func stationFor(src []byte) (string, error) {
	var buf [64]C.char
	C.mh_callsign_decode(cbuf(src), &buf[0], C.size_t(len(buf)))
	r := callsignOutputs(C.GoString(&buf[0]))
	if r["category"] != "standard" {
		return "", unsupported("MMDVMHost transmits network streams with its own callsign as the source, so the source must be a standard callsign it can be configured with")
	}
	return r["callsign"].(string), nil
}

func lsdFromInputs(req request) ([]byte, error) {
	var lsd []byte
	for _, k := range []struct {
		key string
		n   int
	}{{"dst", 6}, {"src", 6}, {"type", 2}, {"meta", 14}} {
		b, bits, err := inBits(req, k.key)
		if err != nil {
			return nil, err
		}
		if bits != 8*k.n {
			return nil, fmt.Errorf("input %s: %d bits, want %d", k.key, bits, 8*k.n)
		}
		lsd = append(lsd, b...)
	}
	return lsd, nil
}

func canOf(lsd []byte) int { return int(uint16(lsd[12])<<8|uint16(lsd[13])) >> 7 & 0xF }

func framesWith(fs []modemFrame, tag byte, sync0, sync1 byte) [][]byte {
	var out [][]byte
	for _, f := range fs {
		if f.tag == tag && f.frame[0] == sync0 && f.frame[1] == sync1 {
			out = append(out, f.frame)
		}
	}
	return out
}

func lsfEncode(req request) (map[string]any, error) {
	lsd, err := lsdFromInputs(req)
	if err != nil {
		return nil, err
	}
	stream := lsd[13]&1 == 1
	station := "N0CALL"
	if stream {
		if station, err = stationFor(lsd[6:12]); err != nil {
			return nil, err
		}
	}
	s, err := openSession(station, canOf(lsd))
	if err != nil {
		return nil, err
	}
	defer s.close()
	s.run(40)
	if stream {
		// One stream frame carries the LSD; CM17Control sends the LSF first.
		err = s.send(netStream(lsd, 0, make([]byte, 16)))
	} else {
		// A packet carries the whole LSF; one byte of RAW data with its CRC.
		lsf := append(append([]byte(nil), lsd...), crc16(lsd)...)
		data := []byte{0x00, 0x00}
		err = s.send(netPacket(lsf, append(data, crc16(data)...)))
	}
	if err != nil {
		return nil, err
	}
	fs := s.run(300)
	out := map[string]any{"mmdvmhost_station": station, "mmdvmhost_modem_frames": len(fs)}
	if l := framesWith(fs, tagHeader, 0x55, 0xF7); len(l) > 0 {
		out["frame"] = bytesOut(l[0])
	}
	return out, nil
}

// spacing is how long the adapter clocks MMDVMHost between network
// frames, in milliseconds of MMDVMHost time.
var spacing = 60

// debug traces readModem to stderr (MH_DEBUG=1).
var debug = os.Getenv("MH_DEBUG") != ""

func streamEncode(req request) (map[string]any, error) {
	lsf, bits, err := inBits(req, "lsf")
	if err != nil {
		return nil, err
	}
	if bits != 240 {
		return nil, fmt.Errorf("lsf: %d bits, want 240", bits)
	}
	cnt, err := inInt(req, "lich_cnt")
	if err != nil {
		return nil, err
	}
	fnb, _, err := inBits(req, "fn")
	if err != nil {
		return nil, err
	}
	payload, _, err := inBits(req, "payload")
	if err != nil {
		return nil, err
	}
	fn := uint16(fnb[0])<<8 | uint16(fnb[1])
	station, err := stationFor(lsf[6:12])
	if err != nil {
		return nil, err
	}
	s, err := openSession(station, canOf(lsf))
	if err != nil {
		return nil, err
	}
	defer s.close()
	s.run(40)
	// CM17Control counts LICH chunks from 0 at the first frame it sends
	// (seen when probing), so the vector's frame is sent after lich_cnt
	// frames with the preceding frame numbers and zero payloads.
	var fs []modemFrame
	for i := 0; i < cnt; i++ {
		if err := s.send(netStream(lsf, (fn&0x7FFF-uint16(cnt-i))&0x7FFF, make([]byte, 16))); err != nil {
			return nil, err
		}
		fs = append(fs, s.run(spacing)...)
	}
	if err := s.send(netStream(lsf, fn, payload)); err != nil {
		return nil, err
	}
	fs = append(fs, s.run(300)...)
	streams := framesWith(fs, tagData, 0xFF, 0x5D)
	out := map[string]any{"mmdvmhost_station": station, "mmdvmhost_stream_frames": len(streams)}
	if len(streams) > cnt {
		out["frame"] = bytesOut(streams[cnt])
	}
	return out, nil
}

func packetEncode(req request) (map[string]any, error) {
	data, bits, err := inBits(req, "data")
	if err != nil {
		return nil, err
	}
	if bits%8 != 0 {
		return nil, fmt.Errorf("data: %d bits, not whole bytes", bits)
	}
	// Any Packet Mode LSF: the vectors judge only the packet frames.
	lsd := make([]byte, 28)
	for i := 0; i < 6; i++ {
		lsd[i] = 0xFF // broadcast destination
	}
	cs := C.CString("N0CALL")
	C.mh_callsign_encode(cs, cbuf(lsd[6:12]))
	C.free(unsafe.Pointer(cs))
	lsf := append(append([]byte(nil), lsd...), crc16(lsd)...)
	s, err := openSession("N0CALL", 0)
	if err != nil {
		return nil, err
	}
	defer s.close()
	s.run(40)
	if err := s.send(netPacket(lsf, append(append([]byte(nil), data...), crc16(data)...))); err != nil {
		return nil, err
	}
	fs := s.run(300)
	var frames []bitsJSON
	for _, f := range framesWith(fs, tagPacket, 0x75, 0xFF) {
		frames = append(frames, bytesOut(f))
	}
	return map[string]any{"frames": frames, "mmdvmhost_modem_frames": len(fs)}, nil
}
