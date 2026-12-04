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
	finalBit := byte((len(bits)+7)%8) // bits used in last byte, minus one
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
		// in the extended addresses, "" is address 0.
		switch {
		case cs == m17.DestinationAll:
			return map[string]any{"category": "broadcast"}, nil
		case cs == "":
			return map[string]any{"category": "reserved"}, nil
		case cs[0] == '#':
			return map[string]any{"category": "extended", "library_text": cs}, nil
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
	lich := m17.DecodeLICH(d[:96])
	vd := m17.ViterbiDecoder{}
	out, _ := vd.DecodePunctured(d[96:], m17.StreamPuncturePattern)
	return map[string]any{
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
