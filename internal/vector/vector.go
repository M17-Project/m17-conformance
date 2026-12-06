// Package vector defines the on-disk test vector format shared by the
// generator and the harness. The JSON Schema in schema/vector.schema.json
// describes the same format.
package vector

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// FormatVersion is the version of the vector file format.
const FormatVersion = 1

// Bits is a bit sequence: lowercase hex, most significant bit first, padded
// with zero bits on the right to a whole number of bytes. N is the number of
// meaningful bits.
type Bits struct {
	Hex string `json:"hex"`
	N   int    `json:"bits"`
}

// FromBits packs a one-bit-per-element slice.
func FromBits(b []byte) Bits {
	out := make([]byte, (len(b)+7)/8)
	for i, v := range b {
		out[i/8] |= (v & 1) << uint(7-i%8)
	}
	return Bits{Hex: hex.EncodeToString(out), N: len(b)}
}

// FromBytes wraps whole bytes.
func FromBytes(b []byte) Bits { return Bits{Hex: hex.EncodeToString(b), N: 8 * len(b)} }

// FromUint takes the low n bits of v.
func FromUint(v uint64, n int) Bits {
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = byte(v>>uint(n-1-i)) & 1
	}
	return FromBits(b)
}

// Unpack returns one bit per element.
func (b Bits) Unpack() ([]byte, error) {
	raw, err := hex.DecodeString(b.Hex)
	if err != nil {
		return nil, err
	}
	if b.N < 0 || len(raw) != (b.N+7)/8 {
		return nil, fmt.Errorf("bit length %d does not match %d hex digits", b.N, len(b.Hex))
	}
	out := make([]byte, b.N)
	for i := range out {
		out[i] = raw[i/8] >> uint(7-i%8) & 1
	}
	for i := b.N; i < 8*len(raw); i++ {
		if raw[i/8]>>uint(7-i%8)&1 != 0 {
			return nil, fmt.Errorf("padding bits after bit %d are not zero", b.N)
		}
	}
	return out, nil
}

// Bytes returns the packed bytes.
func (b Bits) Bytes() ([]byte, error) { return hex.DecodeString(b.Hex) }

// Uint returns the value of up to 64 bits.
func (b Bits) Uint() (uint64, error) {
	bits, err := b.Unpack()
	if err != nil {
		return 0, err
	}
	var v uint64
	for _, x := range bits {
		v = v<<1 | uint64(x)
	}
	return v, nil
}

// CrossCheck records an implementation whose output matched this vector.
type CrossCheck struct {
	Implementation string `json:"implementation"`
	Version        string `json:"version"`
}

// Vector is one test vector, stored as one JSON file.
type Vector struct {
	Format       int      `json:"format"`
	ID           string   `json:"id"`
	Layer        int      `json:"layer"`
	Mode         string   `json:"mode"` // "encode" or "decode"
	Op           string   `json:"op"`
	SpecVersion  string   `json:"spec_version"`
	SpecSections []string `json:"spec_sections"`
	Description  string   `json:"description"`
	Tags         []string `json:"tags"`
	Profile      string   `json:"profile,omitempty"`
	// Inputs are passed to the adapter unchanged.
	Inputs map[string]any `json:"inputs"`
	// Expected are the outputs to compare, by name.
	Expected map[string]any `json:"expected"`
	// Stages lists the expected keys in processing order, for reporting the
	// first stage that differs.
	Stages []string `json:"stages"`
	// Required keys must be present in the adapter's output; the others are
	// compared only when the adapter provides them.
	Required []string `json:"required"`
	// DecoderExpectation, for decode vectors: "exact", "corrected",
	// "flag_error", "reject", "corrected_or_reject", "no_wrong_data" (all,
	// part or none of the expected output may be delivered, but what is
	// delivered must be right; used for interop vectors, F-021) or
	// "unspecified".
	DecoderExpectation string `json:"decoder_expectation,omitempty"`
	// Alternatives are other acceptable results. If the outputs do not match
	// Expected, the vector still passes when every key of one alternative is
	// present in the outputs with the same value. Used where more than one
	// result conforms, for example "the right frame, or a rejection".
	Alternatives []map[string]any `json:"alternatives,omitempty"`
	// Tolerances give the accepted range of each measured output, for
	// vectors whose result is a measurement (baseband transmitter checks).
	Tolerances map[string]Range `json:"tolerances,omitempty"`
	// Seed for any randomized part of the vector (error positions, noise).
	Seed *int64 `json:"seed,omitempty"`
	// Annotations are for people: human-readable forms of the inputs and
	// notes. Adapters must not rely on them.
	Annotations      map[string]any `json:"annotations,omitempty"`
	CrossCheckedWith []CrossCheck   `json:"cross_checked_with"`
}

// Path returns the file path of the vector relative to the vectors root.
func (v *Vector) Path() string { return v.ID + ".json" }

// Validate checks internal consistency.
func (v *Vector) Validate() error {
	if v.ID == "" || strings.ContainsAny(v.ID, " \\") {
		return fmt.Errorf("bad id %q", v.ID)
	}
	if v.Mode != "encode" && v.Mode != "decode" {
		return fmt.Errorf("%s: bad mode %q", v.ID, v.Mode)
	}
	if len(v.SpecSections) == 0 {
		return fmt.Errorf("%s: no spec sections", v.ID)
	}
	for _, k := range v.Required {
		if _, ok := v.Expected[k]; !ok {
			return fmt.Errorf("%s: required key %q not in expected", v.ID, k)
		}
	}
	for _, k := range v.Stages {
		if _, ok := v.Expected[k]; !ok {
			return fmt.Errorf("%s: stage %q not in expected", v.ID, k)
		}
	}
	if len(v.Stages) != len(v.Expected) {
		return fmt.Errorf("%s: stages list %d keys, expected has %d", v.ID, len(v.Stages), len(v.Expected))
	}
	for i, a := range v.Alternatives {
		if len(a) == 0 {
			return fmt.Errorf("%s: alternative %d is empty", v.ID, i)
		}
	}
	if v.Mode == "decode" && v.DecoderExpectation == "" {
		return fmt.Errorf("%s: decode vector without decoder_expectation", v.ID)
	}
	return nil
}

// Range is an accepted interval; a missing bound is open.
type Range struct {
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
}

// Contains reports whether v is within the range.
func (r Range) Contains(v float64) bool {
	return (r.Min == nil || v >= *r.Min) && (r.Max == nil || v <= *r.Max)
}

// DataFile lists a file that is not a vector: baseband samples or a table.
type DataFile struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ManifestEntry lists one vector in manifest.json.
type ManifestEntry struct {
	ID      string   `json:"id"`
	Path    string   `json:"path"`
	Layer   int      `json:"layer"`
	Mode    string   `json:"mode"`
	Op      string   `json:"op"`
	Tags    []string `json:"tags"`
	Profile string   `json:"profile,omitempty"`
}

// Manifest is vectors/manifest.json.
type Manifest struct {
	Format      int             `json:"format"`
	SpecVersion string          `json:"spec_version"`
	SpecCommit  string          `json:"spec_commit"`
	Count       int             `json:"count"`
	Vectors     []ManifestEntry `json:"vectors"`
	DataFiles   []DataFile      `json:"data_files,omitempty"`
}
