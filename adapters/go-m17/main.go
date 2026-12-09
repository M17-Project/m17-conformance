// Command adapter-go-m17 is the m17-conformance adapter for the Go M17
// library github.com/jancona/m17. It is also the worked example of the
// adapter protocol described in README.md, "Writing an adapter".
//
// Protocol: the harness starts this program once per vector, writes one JSON
// request to stdin and reads one JSON response from stdout.
//
//	request:  {"protocol": 1, "id": "...", "op": "...", "mode": "...", "inputs": {...}}
//	response: {"outputs": {...}} or {"unsupported": "reason"} or {"error": "message"}
//
// With -info it prints {"implementation": "...", "version": "..."} instead.
//
// The adapter only calls the library. Where the library has no function for a
// step, the op is reported as unsupported rather than reimplemented here, so a
// pass means the library itself produced the output.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"runtime/debug"

	"github.com/jancona/m17"
)

const libPath = "github.com/jancona/m17"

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

// bitsJSON is the vector format's bit sequence: hex, MSB first, plus length.
type bitsJSON struct {
	Hex  string `json:"hex"`
	Bits int    `json:"bits"`
}

func main() {
	info := flag.Bool("info", false, "print implementation name and version")
	flag.Parse()
	log.SetOutput(io.Discard) // the library logs as it decodes
	out := json.NewEncoder(os.Stdout)
	if *info {
		out.Encode(map[string]string{"implementation": libPath, "version": libVersion()})
		return
	}
	var req request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		out.Encode(response{Error: "bad request: " + err.Error()})
		return
	}
	res, err := handle(req)
	if err != nil {
		var u unsupported
		if asUnsupported(err, &u) {
			out.Encode(response{Unsupported: string(u)})
			return
		}
		out.Encode(response{Error: err.Error()})
		return
	}
	out.Encode(response{Outputs: res})
}

func libVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, d := range bi.Deps {
		if d.Path == libPath {
			return d.Version
		}
	}
	return "unknown"
}

type unsupported string

func (u unsupported) Error() string { return string(u) }

func asUnsupported(err error, u *unsupported) bool {
	v, ok := err.(unsupported)
	if ok {
		*u = v
	}
	return ok
}

// --- input helpers -------------------------------------------------------------

func inBits(req request, key string) ([]byte, error) {
	var b bitsJSON
	if err := json.Unmarshal(req.Inputs[key], &b); err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	raw, err := hex.DecodeString(b.Hex)
	if err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	out := make([]byte, b.Bits)
	for i := range out {
		out[i] = raw[i/8] >> (7 - i%8) & 1
	}
	return out, nil
}

func inBytes(req request, key string) ([]byte, error) {
	b, err := inBits(req, key)
	if err != nil {
		return nil, err
	}
	return pack(b), nil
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

func fromLib(b []m17.Bit) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[i].Byte()
	}
	return out
}

func toPayload(bits []byte) *m17.PayloadBits {
	var p m17.PayloadBits
	for i := range p {
		p[i].Set(bits[i])
	}
	return &p
}

func toSoft(bits []byte) []m17.SoftBit {
	out := make([]m17.SoftBit, len(bits))
	for i, b := range bits {
		if b != 0 {
			out[i] = m17.SoftTrue
		}
	}
	return out
}

func fromSoft(s []m17.SoftBit) []byte {
	out := make([]byte, len(s))
	for i, v := range s {
		if v > m17.SoftMaybe {
			out[i] = 1
		}
	}
	return out
}

func symbolsOut(syms []m17.Symbol) []int {
	out := make([]int, len(syms))
	for i, s := range syms {
		out[i] = int(s)
	}
	return out
}

func puncturePattern(name string) (m17.PuncturePattern, error) {
	switch name {
	case "P1":
		return m17.LSFPuncturePattern, nil
	case "P2":
		return m17.StreamPuncturePattern, nil
	case "P3":
		return m17.PacketPuncturePattern, nil
	}
	return nil, fmt.Errorf("unknown puncture pattern %q", name)
}

// convEncode encodes n bits with the library's encoder. The library takes
// bytes plus the index of the last bit used in the final byte.
func convEncode(bits []byte, pp m17.PuncturePattern) ([]byte, error) {
	finalBit := byte((len(bits) + 7) % 8) // bits used in last byte, minus one
	b, err := m17.ConvolutionalEncode(pack(bits), pp, finalBit)
	if err != nil {
		return nil, err
	}
	return fromLib(b), nil
}

// --- ops ---------------------------------------------------------------------------

func handle(req request) (map[string]any, error) {
	switch req.Op {
	case "crc16":
		d, err := inBytes(req, "data")
		if err != nil {
			return nil, err
		}
		return map[string]any{"crc": uintOut(uint64(m17.CRC(d)), 16)}, nil

	case "callsign_encode":
		cs, err := inString(req, "callsign")
		if err != nil {
			return nil, err
		}
		enc, err := m17.EncodeCallsign(cs)
		if err != nil {
			// The library rejects this input; report that rather than an address.
			return map[string]any{"rejected": err.Error()}, nil
		}
		return map[string]any{"address": bytesOut(enc[:])}, nil

	case "callsign_decode":
		a, err := inBytes(req, "address")
		if err != nil {
			return nil, err
		}
		cs, err := m17.DecodeCallsign(a)
		if err != nil {
			return map[string]any{"rejected": err.Error()}, nil
		}
		// Map the library's conventions to the vector's address categories:
		// "@ALL" is broadcast, a leading "#" marks the library's room range
		// in the extended addresses (hash addresses in spec 2.2.0, whose text
		// is the callsign), "" is address 0.
		switch {
		case cs == m17.DestinationAll:
			return map[string]any{"category": "broadcast"}, nil
		case cs == "":
			return map[string]any{"category": "reserved"}, nil
		case cs[0] == '#':
			return map[string]any{"category": "extended", "callsign": cs}, nil
		}
		return map[string]any{"category": "standard", "callsign": cs}, nil

	case "golay24_encode":
		d, err := inBits(req, "data")
		if err != nil {
			return nil, err
		}
		v := 0
		for _, b := range d {
			v = v<<1 | int(b)
		}
		return map[string]any{"codeword": uintOut(uint64(m17.Encode24(uint16(v))), 24)}, nil

	case "golay24_decode":
		cw, err := inBits(req, "codeword")
		if err != nil {
			return nil, err
		}
		var v uint32
		for _, b := range cw {
			v = v<<1 | uint32(b)
		}
		data, err := m17.HardDecode24(v)
		if err != nil {
			return map[string]any{"uncorrectable": true}, nil
		}
		return map[string]any{"data": uintOut(uint64(data), 12), "uncorrectable": false}, nil

	case "conv_encode":
		in, err := inBits(req, "type1")
		if err != nil {
			return nil, err
		}
		t2, err := convEncode(in, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"type2": bitsOut(t2)}, nil

	case "puncture":
		return nil, unsupported("the library punctures only inside ConvolutionalEncode")

	case "viterbi_decode":
		t3, err := inBits(req, "type3")
		if err != nil {
			return nil, err
		}
		name, _ := inString(req, "pattern")
		pp, err := puncturePattern(name)
		if err != nil {
			return nil, err
		}
		n, err := inInt(req, "type1_bits")
		if err != nil {
			return nil, err
		}
		vd := m17.ViterbiDecoder{}
		out, _ := vd.DecodePunctured(toSoft(t3), pp)
		// The library's decoded buffer starts one byte early (see its decoder.go).
		if len(out) < 1+(n+7)/8 {
			return nil, fmt.Errorf("decoder returned %d bytes", len(out))
		}
		return map[string]any{"type1": bitsOut(unpack(out[1:], n))}, nil

	case "interleave":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		p := m17.InterleaveBits(toPayload(b))
		return map[string]any{"interleaved": bitsOut(fromLib(p[:]))}, nil

	case "deinterleave":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		return map[string]any{"deinterleaved": bitsOut(fromSoft(m17.DeinterleaveSoftBits(toSoft(b))))}, nil

	case "randomize":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		p := m17.RandomizeBits(toPayload(b))
		return map[string]any{"randomized": bitsOut(fromLib(p[:]))}, nil

	case "derandomize":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		return map[string]any{"derandomized": bitsOut(fromSoft(m17.DerandomizeSoftBits(toSoft(b))))}, nil

	case "bits_to_symbols":
		b, err := inBits(req, "bits")
		if err != nil {
			return nil, err
		}
		// The library maps dibits through its exported SymbolMap, indexed by
		// the dibit value (as AppendBits does).
		var syms []m17.Symbol
		for i := 0; i+1 < len(b); i += 2 {
			syms = append(syms, m17.SymbolMap[b[i]<<1|b[i+1]])
		}
		return map[string]any{"symbols": symbolsOut(syms)}, nil

	case "symbols_to_bits":
		var syms []int
		if err := json.Unmarshal(req.Inputs["symbols"], &syms); err != nil {
			return nil, err
		}
		in := make([]m17.Symbol, len(syms))
		for i, s := range syms {
			in[i] = m17.Symbol(s)
		}
		// CalcSoftbits returns a whole payload's worth of soft bits; keep the
		// two per input symbol.
		soft := m17.CalcSoftbits(in)[:2*len(in)]
		return map[string]any{"bits": bitsOut(fromSoft(soft))}, nil

	case "preamble":
		kind, _ := inString(req, "next_sync")
		typ := m17.LSFPreamble
		if kind == "bert" {
			typ = m17.Preamble(1) // the library's BERT preamble constant is unexported
		}
		return map[string]any{"symbols": symbolsOut(m17.AppendPreamble(nil, typ))}, nil

	case "eot":
		return map[string]any{"symbols": symbolsOut(m17.AppendEOT(nil))}, nil

	case "lsf_encode":
		return lsfEncode(req)
	case "lsf_decode":
		return lsfDecode(req)
	case "stream_encode":
		return streamEncode(req)
	case "stream_decode":
		return streamDecode(req)
	case "data_type_specifier":
		v, err := inInt(req, "value")
		if err != nil {
			return nil, err
		}
		p := m17.Packet{Type: m17.PacketType(v)}
		b := p.PayloadBytes() // specifier, empty payload, 2-byte CRC
		return map[string]any{"bytes": bytesOut(b[:len(b)-2])}, nil
	case "sms_encode":
		return nil, unsupported("the library has no SMS encoder: its apps append the NUL themselves before NewPacket")
	case "packet_encode":
		return packetEncode(req)
	case "packet_decode":
		return packetDecode(req)
	case "packet_frame_encode":
		return nil, unsupported("the library packs packet frame metadata only inside Packet.Encode; see packet_encode")
	case "packet_frame_decode":
		return packetFrameDecode(req)
	case "tx_encode":
		return txEncode(req)
	case "tx_decode":
		return txDecode(req)
	case "baseband_decode":
		return basebandDecode(req)
	case "baseband_encode":
		return basebandEncode(req)
	case "prbs9", "bert_frame_encode", "bert_frame_decode", "bert_encode", "bert_receive":
		return nil, unsupported("the library has no BERT mode")
	}
	return nil, unsupported("op " + req.Op + " not implemented by this adapter")
}

func syncBits(w uint16) []byte {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(w>>(15-i)) & 1
	}
	return b
}

func lsfEncode(req request) (map[string]any, error) {
	var lsd []byte
	for _, k := range []string{"dst", "src", "type", "meta"} {
		b, err := inBytes(req, k)
		if err != nil {
			return nil, err
		}
		lsd = append(lsd, b...)
	}
	l := m17.NewLSFFromLSD(lsd) // computes the CRC
	lsfBytes := l.ToBytes()
	type1 := unpack(lsfBytes, 240)
	type2, err := convEncode(type1, nil)
	if err != nil {
		return nil, err
	}
	b, err := m17.ConvolutionalEncode(lsfBytes, m17.LSFPuncturePattern, m17.LSFFinalBit)
	if err != nil {
		return nil, err
	}
	type3 := fromLib(b)
	t4 := m17.InterleaveBits(m17.NewPayloadBits(b))
	type4 := fromLib(t4[:])
	rnd := m17.RandomizeBits(t4)
	randomized := fromLib(rnd[:])
	frame := append(syncBits(m17.LSFSync), randomized...)
	syms := m17.AppendSyncwordSymbols(nil, m17.LSFSync)
	syms = m17.AppendBits(syms, rnd)
	return map[string]any{
		"crc":        bytesOut(l.CRC[:]),
		"type1":      bitsOut(type1),
		"type2":      bitsOut(type2),
		"type3":      bitsOut(type3),
		"type4":      bitsOut(type4),
		"randomized": bitsOut(randomized),
		"frame":      bitsOut(frame),
		"symbols":    symbolsOut(syms),
	}, nil
}

func lsfDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	soft := m17.DerandomizeSoftBits(toSoft(frame[16:]))
	type4 := fromSoft(soft)
	d := m17.DeinterleaveSoftBits(soft)
	vd := m17.ViterbiDecoder{}
	out, _ := vd.DecodePunctured(d, m17.LSFPuncturePattern)
	lsfBytes := out[1 : m17.LSFLen+1]
	l := m17.NewLSFFromBytes(lsfBytes)
	return map[string]any{
		"type4":  bitsOut(type4),
		"type3":  bitsOut(fromSoft(d)),
		"type1":  bytesOut(lsfBytes),
		"dst":    bytesOut(l.Dst[:]),
		"src":    bytesOut(l.Src[:]),
		"type":   bytesOut(l.Type[:]),
		"meta":   bytesOut(l.Meta[:]),
		"crc":    bytesOut(l.CRC[:]),
		"crc_ok": l.CheckCRC(),
	}, nil
}

func streamEncode(req request) (map[string]any, error) {
	lsfBytes, err := inBytes(req, "lsf")
	if err != nil {
		return nil, err
	}
	cnt, err := inInt(req, "lich_cnt")
	if err != nil {
		return nil, err
	}
	fnBits, err := inBits(req, "fn")
	if err != nil {
		return nil, err
	}
	fn := uint16(pack(fnBits)[0])<<8 | uint16(pack(fnBits)[1])
	payload, err := inBytes(req, "payload")
	if err != nil {
		return nil, err
	}
	l := m17.NewLSFFromBytes(lsfBytes)
	// LICH: 5 LSF bytes plus LICH_CNT in the top 3 bits of the sixth byte.
	lich := append(append([]byte(nil), lsfBytes[cnt*5:cnt*5+5]...), byte(cnt)<<5)
	encLICH := m17.EncodeLICH(lich)
	lichBits := make([]m17.Bit, 96)
	for i, v := range unpack(encLICH, 96) {
		lichBits[i].Set(v)
	}
	sd := m17.NewStreamDatagram(0, fn, l, payload)
	combined, err := m17.ConvolutionalEncodeStream(lichBits, sd)
	if err != nil {
		return nil, err
	}
	type1 := append(append([]byte(nil), fnBits...), unpack(payload, 128)...)
	type2, err := convEncode(type1, nil)
	if err != nil {
		return nil, err
	}
	t4 := m17.InterleaveBits(m17.NewPayloadBits(combined))
	type4 := fromLib(t4[:])
	rnd := m17.RandomizeBits(t4)
	randomized := fromLib(rnd[:])
	frame := append(syncBits(m17.StreamSync), randomized...)
	syms := m17.AppendSyncwordSymbols(nil, m17.StreamSync)
	syms = m17.AppendBits(syms, rnd)
	c := fromLib(combined)
	return map[string]any{
		"lich":         bytesOut(lich),
		"lich_encoded": bytesOut(encLICH),
		"type1":        bitsOut(type1),
		"type2":        bitsOut(type2),
		"type3":        bitsOut(c[96:]),
		"combined":     bitsOut(c),
		"type4":        bitsOut(type4),
		"randomized":   bitsOut(randomized),
		"frame":        bitsOut(frame),
		"symbols":      symbolsOut(syms),
	}, nil
}

func streamDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	soft := m17.DerandomizeSoftBits(toSoft(frame[16:]))
	type4 := fromSoft(soft)
	d := m17.DeinterleaveSoftBits(soft)
	lich, lichOK := m17.DecodeLICHChecked(d[:96])
	vd := m17.ViterbiDecoder{}
	out, _ := vd.DecodePunctured(d[96:], m17.StreamPuncturePattern)
	return map[string]any{
		"lich_ok":    lichOK,
		"type4":      bitsOut(type4),
		"combined":   bitsOut(fromSoft(d)),
		"lich":       bytesOut(lich),
		"lich_cnt":   int(lich[5] >> 5),
		"lich_chunk": bytesOut(lich[:5]),
		"type1":      bytesOut(out[1:19]),
		"fn":         bytesOut(out[1:3]),
		"payload":    bytesOut(out[3:19]),
	}, nil
}

// --- packets and transmissions ------------------------------------------------

func inBitsList(req request, key string) ([][]byte, error) {
	var l []bitsJSON
	if err := json.Unmarshal(req.Inputs[key], &l); err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	var out [][]byte
	for _, b := range l {
		raw, err := hex.DecodeString(b.Hex)
		if err != nil {
			return nil, err
		}
		out = append(out, unpack(raw, b.Bits))
	}
	return out, nil
}

func inSymbols(req request, key string) ([]m17.Symbol, error) {
	var v []int
	if err := json.Unmarshal(req.Inputs[key], &v); err != nil {
		return nil, fmt.Errorf("input %s: %w", key, err)
	}
	out := make([]m17.Symbol, len(v))
	for i, s := range v {
		out[i] = m17.Symbol(s)
	}
	return out, nil
}

// symbolsToBits hard-decides symbols with the library's soft-bit mapping.
func symbolsToBits(syms []m17.Symbol) []byte {
	var out []byte
	for len(syms) > 0 {
		n := min(len(syms), m17.SymbolsPerPayload)
		out = append(out, fromSoft(m17.CalcSoftbits(syms[:n])[:2*n])...)
		syms = syms[n:]
	}
	return out
}

// newPacket splits Application Packet Data into the library's type and
// payload with the library's own specifier decoder (DecodePacketType, as
// NewPacketFromBytes uses since v0.10.6).
func newPacket(lsf *m17.LSF, data []byte) (*m17.Packet, error) {
	t, size, err := m17.DecodePacketType(data)
	if err != nil {
		return nil, err
	}
	p := &m17.Packet{LSF: lsf, Type: t, Payload: append([]byte(nil), data[size:]...)}
	p.CalcCRC()
	return p, nil
}

func dummyPacketLSF() *m17.LSF {
	l, _ := m17.NewLSF("N0CALL", "N1CALL", m17.LSFTypePacket, m17.LSFDataTypeData, 0)
	l.CalcCRC()
	return &l
}

func packetEncode(req request) (map[string]any, error) {
	data, err := inBytes(req, "data")
	if err != nil {
		return nil, err
	}
	p, err := newPacket(dummyPacketLSF(), data)
	if err != nil {
		return nil, err
	}
	syms, err := p.Encode()
	if err != nil {
		return nil, err
	}
	// preamble + LSF, then the packet frames, then EoT: 192 symbols each.
	var frames []bitsJSON
	for off := 2 * 192; off+192 < len(syms); off += 192 {
		frames = append(frames, bitsOut(symbolsToBits(syms[off:off+192])))
	}
	return map[string]any{"crc": uintOut(uint64(p.CRC), 16), "frames": frames}, nil
}

// packetFrameBytes decodes one packet frame with the library's steps
// (as its Decoder does): 26 bytes, the last holding EOF and the counter.
func packetFrameBytes(frame []byte) []byte {
	soft := m17.DerandomizeSoftBits(toSoft(frame[16:]))
	d := m17.DeinterleaveSoftBits(soft)
	vd := m17.ViterbiDecoder{}
	out, _ := vd.DecodePunctured(d, m17.PacketPuncturePattern)
	return out[1:27]
}

func packetFrameDecode(req request) (map[string]any, error) {
	frame, err := inBits(req, "frame")
	if err != nil {
		return nil, err
	}
	b := packetFrameBytes(frame)
	return map[string]any{
		"type1":   bitsOut(unpack(b, 206)),
		"chunk":   bytesOut(b[:25]),
		"eof":     b[25]>>7 == 1,
		"counter": int(b[25] >> 2 & 0x1F),
	}, nil
}

// rx feeds frames to the library's Decoder and records its callbacks.
type rx struct {
	d            *m17.Decoder
	lsf          []byte
	lsfFromLICH  bool
	completeAt   int
	streamFrames int
	fns          []int
	payloads     []bitsJSON
	packet       []byte
	packetSeen   bool
	bert         bool
}

func newRx() *rx {
	r := &rx{completeAt: -1}
	r.d = m17.NewDecoder(
		func(l m17.LSF, _ float64) error { r.lsf = l.ToBytes(); return nil },
		func(_ m17.LSF, payload []byte, _, fn uint16, _ float64) error {
			r.fns = append(r.fns, int(fn))
			r.payloads = append(r.payloads, bytesOut(payload[:16]))
			return nil
		},
		func(l m17.LSF, _ float64) error {
			if r.lsf == nil {
				r.lsf, r.lsfFromLICH, r.completeAt = l.ToBytes(), true, r.streamFrames
			}
			return nil
		},
		func(m17.LSF, uint16, uint16, float64) error { return nil },
		func(_ m17.LSF, payload []byte, _ float64) error { r.packet = payload; return nil },
	)
	return r
}

func syncSymbols(w uint16) []m17.Symbol { return m17.AppendSyncwordSymbols(nil, w) }

func equalSyms(a, b []m17.Symbol) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// feed classifies 192-symbol blocks by their sync burst (the library finds
// frames in its modem code, which works on samples, not symbols) and passes
// each to Decoder.DecodeFrame.
func (r *rx) feed(syms []m17.Symbol) error {
	if len(syms)%192 != 0 {
		return fmt.Errorf("%d symbols is not a whole number of frames", len(syms))
	}
	eot := m17.AppendEOT(nil)
	pre := m17.AppendPreamble(nil, m17.LSFPreamble)
	for off := 0; off < len(syms); off += 192 {
		blk := syms[off : off+192]
		if off == 0 && equalSyms(blk, pre) {
			continue
		}
		if equalSyms(blk, eot) {
			r.d.DecodeFrame(m17.EOTMarker, nil)
			continue
		}
		var typ uint16
		for _, w := range []uint16{m17.LSFSync, m17.StreamSync, m17.PacketSync, m17.BERTSync} {
			if equalSyms(blk[:8], syncSymbols(w)) {
				typ = w
			}
		}
		switch typ {
		case 0:
			if off == 0 && blk[0] == -3 { // BERT preamble
				r.bert = true
				continue
			}
			return fmt.Errorf("no sync burst at symbol %d", off)
		case m17.BERTSync:
			r.bert = true
			continue
		case m17.StreamSync:
			r.streamFrames++
		case m17.PacketSync:
			r.packetSeen = true
		}
		r.d.DecodeFrame(typ, m17.CalcSoftbits(blk[8:]))
	}
	return nil
}

func (r *rx) outputs() map[string]any {
	out := map[string]any{"lsf_crc_ok": r.lsf != nil}
	if r.lsf != nil {
		out["lsf"] = bytesOut(r.lsf)
	}
	if r.lsfFromLICH {
		// completeAt counted the frame being decoded, so it is one past its index.
		out["lsf_complete_frame"] = r.completeAt - 1
	}
	if len(r.fns) > 0 || r.streamFrames > 0 {
		out["fns"] = r.fns
		out["payloads"] = r.payloads
		eos := false
		for _, f := range r.fns {
			eos = eos || f&0x8000 != 0
		}
		out["eos"] = eos
	}
	if r.packetSeen {
		// The Decoder delivers a packet only if it is complete and its CRC
		// checks, so it cannot tell the two failures apart.
		out["packet_crc_ok"] = r.packet != nil
		if r.packet != nil {
			out["packet_complete"] = true
			out["packet_data"] = bytesOut(r.packet[:len(r.packet)-2])
		}
	}
	return out
}

func packetDecode(req request) (map[string]any, error) {
	frames, err := inBitsList(req, "frames")
	if err != nil {
		return nil, err
	}
	// The Decoder accepts packet frames only after a packet LSF.
	r := newRx()
	lsfSyms := m17.AppendPreamble(nil, m17.LSFPreamble)
	b, err := m17.ConvolutionalEncode(dummyPacketLSF().ToBytes(), m17.LSFPuncturePattern, m17.LSFFinalBit)
	if err != nil {
		return nil, err
	}
	lsfSyms = append(m17.AppendSyncwordSymbols(lsfSyms, m17.LSFSync), m17.AppendBits(nil, m17.RandomizeBits(m17.InterleaveBits(m17.NewPayloadBits(b))))...)
	syms := lsfSyms
	for _, f := range frames {
		syms = append(syms, m17.AppendBits(m17.AppendSyncwordSymbols(nil, m17.PacketSync), toPayload(f[16:]))...)
	}
	if err := r.feed(syms); err != nil {
		return nil, err
	}
	o := r.outputs()
	res := map[string]any{"crc_ok": o["packet_crc_ok"]}
	if r.packet != nil {
		res["complete"] = true
		res["data"] = o["packet_data"]
	}
	return res, nil
}

func txEncode(req request) (map[string]any, error) {
	mode, _ := inString(req, "mode")
	switch mode {
	case "bert":
		return nil, unsupported("the library has no BERT mode")
	case "packet":
		lsfBytes, err := inBytes(req, "lsf")
		if err != nil {
			return nil, err
		}
		data, err := inBytes(req, "data")
		if err != nil {
			return nil, err
		}
		p, err := newPacket(m17.NewLSFFromBytes(lsfBytes), data)
		if err != nil {
			return nil, err
		}
		syms, err := p.Encode()
		if err != nil {
			return nil, err
		}
		return map[string]any{"symbols": symbolsOut(syms)}, nil
	case "stream":
		// As the library's modems transmit a stream (modem.generateLSFSymbols
		// and generateStreamSymbols, which are unexported): preamble, LSF,
		// then each frame with LICH_CNT = FN mod 6, then EoT.
		lsfBytes, err := inBytes(req, "lsf")
		if err != nil {
			return nil, err
		}
		payloads, err := inBitsList(req, "payloads")
		if err != nil {
			return nil, err
		}
		l := m17.NewLSFFromBytes(lsfBytes)
		syms := m17.AppendPreamble(nil, m17.LSFPreamble)
		b, err := m17.ConvolutionalEncode(l.ToBytes(), m17.LSFPuncturePattern, m17.LSFFinalBit)
		if err != nil {
			return nil, err
		}
		syms = m17.AppendSyncwordSymbols(syms, m17.LSFSync)
		syms = m17.AppendBits(syms, m17.RandomizeBits(m17.InterleaveBits(m17.NewPayloadBits(b))))
		for i, p := range payloads {
			fn := uint16(i) & 0x7FFF
			if i == len(payloads)-1 {
				fn |= 0x8000
			}
			sd := m17.NewStreamDatagram(0, fn, l, pack(p))
			cnt := int(fn&0x7FFF) % 6
			lich := append(append([]byte(nil), l.ToBytes()[cnt*5:cnt*5+5]...), byte(cnt)<<5)
			lichBits := make([]m17.Bit, 96)
			for j, v := range unpack(m17.EncodeLICH(lich), 96) {
				lichBits[j].Set(v)
			}
			c, err := m17.ConvolutionalEncodeStream(lichBits, sd)
			if err != nil {
				return nil, err
			}
			syms = m17.AppendSyncwordSymbols(syms, m17.StreamSync)
			syms = m17.AppendBits(syms, m17.RandomizeBits(m17.InterleaveBits(m17.NewPayloadBits(c))))
		}
		syms = m17.AppendEOT(syms)
		return map[string]any{"symbols": symbolsOut(syms)}, nil
	}
	return nil, fmt.Errorf("unknown mode %q", mode)
}

func txDecode(req request) (map[string]any, error) {
	syms, err := inSymbols(req, "symbols")
	if err != nil {
		return nil, err
	}
	r := newRx()
	if err := r.feed(syms); err != nil {
		return nil, err
	}
	if r.bert {
		return nil, unsupported("the library has no BERT mode")
	}
	return r.outputs(), nil
}
