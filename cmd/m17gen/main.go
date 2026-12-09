// Command m17gen generates the M17 conformance vectors from the clean-room
// implementation in internal/m17.
//
// Usage: m17gen [-out vectors] [-crosscheck crosscheck]
//
// The output is deterministic: the same source always produces byte-identical
// files.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/M17-Project/m17-conformance/internal/m17"
	"github.com/M17-Project/m17-conformance/internal/vector"
)

// Spec sections, numbered as in the built PDF of spec 2.2.0.
const (
	secDibit      = "1.2 Dibit, Symbol, and Frequency-shift"
	secPreamble   = "1.4.1 Preamble"
	secRandomizer = "1.4.4 Randomizer"
	secEOT        = "1.4.5 End of Transmission Marker"
	secTx         = "1.4 Transmission"
	secFrame      = "2.1 Frame"
	secFEC        = "2.2 Forward Error Correction"
	secSync       = "2.4 Synchronization Burst"
	secLSD        = "2.5.1 Link Setup Data"
	secLSF        = "2.5.2 Link Setup Frame"
	secCRC        = "2.6 CRC"
	secLSFFEC     = "2.7 LSF Contents ECC/FEC"
	secStreamMode = "2.8 Stream Mode"
	secStream     = "2.8.1 Stream Frames"
	secSuperframe = "2.8.2 Stream Superframes"
	secPacketMode = "2.9 Packet Mode"
	secPacket     = "2.9.1 Packet Frames"
	secPacketSF   = "2.9.2 Packet Superframes"
	secBERTMode   = "2.10 BERT Mode"
	secBERT       = "2.10.1 BERT Frames"
	secType       = "3.1.2 TYPE"
	secMeta       = "3.1.3 META"
	secEnc        = "3.2.2 Encryption Types"
	secSig        = "3.2.5 Digital Signatures"
	secPacketType = "3.3.1 Packet Mode LSF TYPE"
	secPacketData = "3.3.2 Packet Data"
	secAlphabet   = "A.1 The M17 alphabet"
	secCallEnc    = "A.2 Callsign Encoding"
	secAddrSpace  = "A.3 Encoded Addresses"
	secRandSeq    = "B Randomizer Sequence"
	secConv       = "C Convolutional Encoder"
	secGolay      = "D Golay Encoder"
	secPuncture   = "E Code Puncturing"
	secInterleave = "F Interleaving"
	secPRBS       = "G.1 PRBS Generation"
	secPRBSRx     = "G.2 PRBS Receiver"
	sec4FSK       = "1.1 4-level Frequency-shift Keying Modulation"
	sec4FSKGen    = "1.3 4FSK Generation"
	secTolerance  = "1.5 Tolerances and Polarity"
)

type generator struct {
	vectors    []*vector.Vector
	files      map[string][]byte // data files by path relative to the output
	ids        map[string]bool
	crossCheck map[string][]vector.CrossCheck
}

func (g *generator) add(v *vector.Vector) {
	v.Format = vector.FormatVersion
	v.SpecVersion = m17.SpecVersion
	if v.Tags == nil {
		v.Tags = []string{}
	}
	sort.Strings(v.Tags)
	if v.Required == nil {
		v.Required = []string{}
	}
	if v.Stages == nil {
		v.Stages = []string{}
	}
	if v.Expected == nil {
		v.Expected = map[string]any{}
	}
	v.CrossCheckedWith = g.crossCheck[v.ID]
	if v.CrossCheckedWith == nil {
		v.CrossCheckedWith = []vector.CrossCheck{}
	}
	if g.ids[v.ID] {
		log.Fatalf("duplicate vector id %s", v.ID)
	}
	if err := v.Validate(); err != nil {
		log.Fatal(err)
	}
	g.ids[v.ID] = true
	g.vectors = append(g.vectors, v)
}

func main() {
	out := flag.String("out", "vectors", "output directory")
	cc := flag.String("crosscheck", "crosscheck", "directory of recorded cross-check results")
	flag.Parse()

	g := &generator{ids: map[string]bool{}, files: map[string][]byte{}}
	var err error
	g.crossCheck, err = loadCrossChecks(*cc)
	if err != nil {
		log.Fatal(err)
	}

	g.layer1()
	g.layer2()
	g.layer3()
	g.layer4()
	g.layer5()

	if err := g.write(*out); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %d vectors to %s\n", len(g.vectors), *out)
}

func marshal(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

// write replaces every .json file under out with the generated set.
func (g *generator) write(out string) error {
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(p, ".json") || strings.HasSuffix(p, ".f32")) {
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(g.vectors, func(i, j int) bool { return g.vectors[i].ID < g.vectors[j].ID })
	pin, err := readPin()
	if err != nil {
		return err
	}
	man := vector.Manifest{
		Format:      vector.FormatVersion,
		SpecVersion: m17.SpecVersion,
		SpecCommit:  pin["commit"],
		Count:       len(g.vectors),
		Vectors:     []vector.ManifestEntry{},
	}
	if pin["version"] != m17.SpecVersion {
		return fmt.Errorf("spec/PIN version %s does not match package version %s", pin["version"], m17.SpecVersion)
	}
	for _, v := range g.vectors {
		p := filepath.Join(out, filepath.FromSlash(v.Path()))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, marshal(v), 0o644); err != nil {
			return err
		}
		man.Vectors = append(man.Vectors, vector.ManifestEntry{
			ID: v.ID, Path: v.Path(), Layer: v.Layer, Mode: v.Mode, Op: v.Op, Tags: v.Tags, Profile: v.Profile,
		})
	}
	paths := make([]string, 0, len(g.files))
	for p := range g.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		b := g.files[rel]
		p := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		man.DataFiles = append(man.DataFiles, vector.DataFile{Path: rel, Bytes: len(b), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))})
	}
	// Remove directories left empty by deleted vectors.
	removeEmptyDirs(out)
	return os.WriteFile(filepath.Join(out, "manifest.json"), marshal(man), 0o644)
}

func removeEmptyDirs(root string) {
	var dirs []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != root {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		os.Remove(dirs[i]) // fails, harmlessly, if not empty
	}
}

func readPin() (map[string]string, error) {
	b, err := os.ReadFile("spec/PIN")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m, nil
}

// loadCrossChecks reads crosscheck/*.json, written by `m17harness run -record`.
func loadCrossChecks(dir string) (map[string][]vector.CrossCheck, error) {
	res := map[string][]vector.CrossCheck{}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var rec struct {
			Implementation string   `json:"implementation"`
			Version        string   `json:"version"`
			Matched        []string `json:"matched"`
		}
		if err := json.Unmarshal(b, &rec); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		for _, id := range rec.Matched {
			res[id] = append(res[id], vector.CrossCheck{Implementation: rec.Implementation, Version: rec.Version})
		}
	}
	return res, nil
}

// bits is a shorthand for vector.FromBits.
func bits(b []byte) vector.Bits { return vector.FromBits(b) }

func symbols(b []byte) []int { return m17.BitsToSymbols(b) }
