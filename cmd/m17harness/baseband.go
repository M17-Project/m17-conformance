package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

// prepareInputs returns the inputs to send to the adapter. Baseband decode
// vectors name their samples file relative to the vectors directory; the
// adapter gets an absolute path. Baseband encode vectors get an output file
// in a fresh temporary directory, returned so the caller can read it.
func prepareInputs(v *vector.Vector, vectorsDir string) (map[string]any, string, error) {
	in := make(map[string]any, len(v.Inputs)+1)
	for k, x := range v.Inputs {
		in[k] = x
	}
	if f, ok := in["samples_file"].(string); ok {
		abs, err := filepath.Abs(filepath.Join(vectorsDir, filepath.FromSlash(f)))
		if err != nil {
			return nil, "", err
		}
		in["samples_file"] = abs
	}
	if v.Op != "baseband_encode" {
		return in, "", nil
	}
	dir, err := os.MkdirTemp("", "m17harness-")
	if err != nil {
		return nil, "", err
	}
	out := filepath.Join(dir, "tx.f32")
	in["output_file"] = out
	return in, out, nil
}

// readF32 reads raw little-endian float32 samples.
func readF32(path string) ([]float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("%d bytes is not a whole number of float32 samples", len(b))
	}
	y := make([]float64, len(b)/4)
	for i := range y {
		y[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
	}
	return y, nil
}

// judgeTransmitter measures the adapter's baseband with the reference
// receiver and reports each measurement against the vector's tolerances.
// The tolerances are this project's, not the spec's, so the result is
// always informational (FINDINGS.md F-017, F-019).
func judgeTransmitter(v *vector.Vector, outputs map[string]any, file string, r Result) Result {
	rate, ok := outputs["sample_rate"].(float64)
	if !ok || rate <= 0 || rate != math.Trunc(rate) {
		r.Status, r.Message = Error, "adapter did not report sample_rate"
		return r
	}
	y, err := readF32(file)
	if err != nil {
		r.Status, r.Message = Error, "reading the adapter's samples: "+err.Error()
		return r
	}
	want, ok := intsOf(v.Expected["symbols"])
	if !ok {
		r.Status, r.Message = Error, "vector has no expected symbols"
		return r
	}
	m := m17.MeasureTx(y, int(rate), want)
	r.Status = Info
	r.ExpectationNote = "measured against stated tolerances; not judged"
	if !m.Found {
		r.Message = "reference receiver did not find the expected symbols"
		r.Outputs = map[string]any{"sample_rate": rate, "samples": len(y)}
		return r
	}
	meas := map[string]float64{
		"symbol_errors":   float64(m.SymbolErrors),
		"polarity":        float64(m.Polarity),
		"hz_per_unit":     m.HzPerUnit,
		"offset_hz":       m.OffsetHz,
		"rms_error":       m.RMSError,
		"out_of_band":     m.OutOfBand,
		"symbol_rate_ppm": m.SymbolRatePPM,
	}
	out := map[string]any{"sample_rate": rate, "samples": len(y)}
	// An adapter whose implementation states no deviation for its output
	// reports its samples in its own unit ("s16", say). The level, the
	// offset and the sign of a deviation then depend on hardware the
	// implementation does not describe, so they are reported in that unit
	// and not compared with tolerances stated in Hz.
	unit, _ := outputs["unit"].(string)
	notHz := map[string]bool{}
	if unit != "" && unit != "hz" {
		out["unit"] = unit
		notHz = map[string]bool{"hz_per_unit": true, "offset_hz": true, "polarity": true}
		meas[unit+"_per_unit"] = meas["hz_per_unit"]
		meas["offset_"+unit] = meas["offset_hz"]
		delete(meas, "hz_per_unit")
		delete(meas, "offset_hz")
	}
	var keys []string
	for k := range meas {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var outside []string
	within := 0
	for _, k := range keys {
		out[k] = round6(meas[k])
		tol, ok := v.Tolerances[k]
		if !ok || notHz[k] {
			continue
		}
		if tol.Contains(meas[k]) {
			within++
		} else {
			outside = append(outside, fmt.Sprintf("%s %s (tolerance %s)", k, fmtMeas(meas[k]), fmtRange(tol)))
		}
	}
	r.Outputs = out
	if len(outside) == 0 {
		r.Message = fmt.Sprintf("within all %d stated tolerances", within)
	} else {
		r.Message = "outside stated tolerance: " + strings.Join(outside, "; ")
	}
	if len(notHz) > 0 {
		r.Message += fmt.Sprintf("; output in %s, so level, offset and polarity not compared", unit)
	}
	return r
}

func intsOf(x any) ([]int, bool) {
	switch a := norm(x).(type) {
	case []any:
		out := make([]int, len(a))
		for i, e := range a {
			f, ok := e.(float64)
			if !ok {
				return nil, false
			}
			out[i] = int(f)
		}
		return out, true
	}
	return nil, false
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func fmtMeas(v float64) string { return fmt.Sprintf("%.4g", v) }

func fmtRange(r vector.Range) string {
	switch {
	case r.Min != nil && r.Max != nil:
		return fmt.Sprintf("%g to %g", *r.Min, *r.Max)
	case r.Min != nil:
		return fmt.Sprintf(">= %g", *r.Min)
	case r.Max != nil:
		return fmt.Sprintf("<= %g", *r.Max)
	}
	return "any"
}
