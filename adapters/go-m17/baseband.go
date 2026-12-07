package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/jancona/m17"
	"github.com/jancona/m17/modem"
)

// Layer 5 through the library's public baseband API (modem package, from
// v0.10.5): DecodeBaseband for the receiver and StreamBaseband /
// PacketBaseband for the transmitter. Both work in Hz of deviation, the
// vectors' unit, so samples pass through unscaled.

// isBERT reports whether a baseband vector carries BERT frames. The receiver
// reports only LSF, stream, packet and EOT frames, and the inputs are
// samples, so the vector id is the only place that says what they carry.
func isBERT(req request) bool {
	if m, err := inString(req, "mode"); err == nil && m == "bert" {
		return true
	}
	return strings.Contains(req.ID, "/bert-")
}

func basebandDecode(req request) (map[string]any, error) {
	if isBERT(req) {
		return nil, unsupported("the library has no BERT mode")
	}
	rate, err := inInt(req, "sample_rate")
	if err != nil {
		return nil, err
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
	y := make([]float64, len(b)/4)
	for i := range y {
		y[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
	}
	r := newRx()
	// The sink runs on the receiver's goroutine, one frame at a time, and
	// DecodeBaseband returns only after the last call, so r is not shared.
	sink := func(typ uint16, soft []m17.SoftBit) {
		switch typ {
		case m17.StreamSync:
			r.streamFrames++
		case m17.PacketSync:
			r.packetSeen = true
		}
		r.d.DecodeFrame(typ, soft)
	}
	if err := modem.DecodeBaseband(y, rate, sink); err != nil {
		return nil, err
	}
	return r.outputs(), nil
}

func basebandEncode(req request) (map[string]any, error) {
	mode, _ := inString(req, "mode")
	path, err := inString(req, "output_file")
	if err != nil {
		return nil, err
	}
	var y []float64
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
		if y, err = modem.PacketBaseband(*p); err != nil {
			return nil, err
		}
	case "stream":
		lsfBytes, err := inBytes(req, "lsf")
		if err != nil {
			return nil, err
		}
		payloads, err := inBitsList(req, "payloads")
		if err != nil {
			return nil, err
		}
		l := m17.NewLSFFromBytes(lsfBytes)
		frames := make([]m17.StreamDatagram, len(payloads))
		for i, p := range payloads {
			fn := uint16(i) & 0x7FFF
			if i == len(payloads)-1 {
				fn |= 0x8000
			}
			frames[i] = m17.NewStreamDatagram(0, fn, l, pack(p))
		}
		if y, err = modem.StreamBaseband(frames); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown mode %q", mode)
	}
	out := make([]byte, 4*len(y))
	for i, v := range y {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(float32(v)))
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"sample_rate": modem.BasebandSampleRate, "samples": len(y)}, nil
}
