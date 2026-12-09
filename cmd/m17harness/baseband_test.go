package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

func loadVector(t *testing.T, id string) *vector.Vector {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "vectors", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var v vector.Vector
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return &v
}

func writeF32(t *testing.T, y []float64) string {
	t.Helper()
	b := make([]byte, 4*len(y))
	for i, v := range y {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(float32(v)))
	}
	p := filepath.Join(t.TempDir(), "tx.f32")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestJudgeTransmitter runs the transmitter check on the generator's own
// output (within every tolerance) and on faulty transmitters.
func TestJudgeTransmitter(t *testing.T) {
	v := loadVector(t, "baseband/encode/packet")
	want, _ := intsOf(v.Expected["symbols"])
	for _, c := range []struct {
		name, msg string
		imp       m17.Impairments
		rate      int
	}{
		{"reference 48k", "within all 6 stated tolerances", m17.Impairments{}, 48000},
		{"reference 24k", "within all 6 stated tolerances", m17.Impairments{}, 24000},
		{"inverted", "polarity -1", m17.Impairments{Invert: true}, 48000},
		{"deviation x1.2", "hz_per_unit 960", m17.Impairments{DevScale: 1.2}, 48000},
		{"clock +500 ppm", "symbol_rate_ppm", m17.Impairments{ClockPPM: 500}, 48000},
	} {
		b := m17.Baseband{Pulse: m17.NewPulse(c.rate, 8), PadSymbols: 5, Imp: c.imp}
		f := writeF32(t, b.Modulate(want))
		r := judgeTransmitter(v, map[string]any{"sample_rate": float64(c.rate)}, f, Result{})
		if r.Status != Info || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: %s %q, want message containing %q", c.name, r.Status, r.Message, c.msg)
		}
	}

	// Output in the implementation's own unit: inverted and at s16 level,
	// but only the unit-free measurements are compared.
	b := m17.Baseband{Pulse: m17.NewPulse(48000, 8), PadSymbols: 5, Imp: m17.Impairments{Invert: true, DevScale: 9}}
	f := writeF32(t, b.Modulate(want))
	r := judgeTransmitter(v, map[string]any{"sample_rate": 48000.0, "unit": "s16"}, f, Result{})
	if r.Status != Info || !strings.HasPrefix(r.Message, "within all 4 stated tolerances; output in s16") {
		t.Errorf("s16: %s %q", r.Status, r.Message)
	}
	if got := r.Outputs["s16_per_unit"].(float64); math.Abs(got-7200) > 10 {
		t.Errorf("s16_per_unit %g, want 7200", got)
	}
	if _, ok := r.Outputs["hz_per_unit"]; ok {
		t.Error("hz_per_unit reported for s16 output")
	}
}

func TestPrepareInputs(t *testing.T) {
	v := loadVector(t, "baseband/decode/voice-48k-span8-p000")
	in, out, err := prepareInputs(v, filepath.Join("..", "..", "vectors"))
	if err != nil || out != "" {
		t.Fatal(err, out)
	}
	p := in["samples_file"].(string)
	if !filepath.IsAbs(p) {
		t.Errorf("samples_file %s is not absolute", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Error(err)
	}
	if v.Inputs["samples_file"] == p {
		t.Error("vector inputs were modified")
	}
}
