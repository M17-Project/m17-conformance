// Command m17harness runs an M17 implementation, through its adapter, against
// the conformance vectors and reports the results.
//
//	m17harness run -adapter PATH [selection] [-json FILE] [-record FILE]
//	m17harness list [selection]
//
// Selection flags: -layer, -mode, -op, -tag, -id (glob, may repeat with commas).
// The exit status is 1 if any vector fails or errors, 2 on usage errors.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/M17-Project/m17-conformance/internal/vector"
)

const protocolVersion = 1

func usage() {
	fmt.Fprintf(os.Stderr, `usage:
  m17harness run -adapter PATH [selection] [-v] [-json FILE] [-record FILE]
  m17harness list [selection]

selection:
`)
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	selFlags(fs)
	fs.PrintDefaults()
	os.Exit(2)
}

type selection struct {
	vectors string
	layers  string
	mode    string
	ops     string
	tags    string
	ids     string
}

func selFlags(fs *flag.FlagSet) *selection {
	s := &selection{}
	fs.StringVar(&s.vectors, "vectors", "vectors", "vectors directory (contains manifest.json)")
	fs.StringVar(&s.layers, "layer", "", "comma-separated layers, e.g. 1,2")
	fs.StringVar(&s.mode, "mode", "", "encode or decode")
	fs.StringVar(&s.ops, "op", "", "comma-separated ops, e.g. lsf_encode,crc16")
	fs.StringVar(&s.tags, "tag", "", "comma-separated tags; a vector matches if it has any")
	fs.StringVar(&s.ids, "id", "", "comma-separated id globs, e.g. 'lsf/*/voice-*'")
	return s
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func (s *selection) match(e vector.ManifestEntry) bool {
	if l := split(s.layers); l != nil && !contains(l, fmt.Sprint(e.Layer)) {
		return false
	}
	if s.mode != "" && s.mode != e.Mode {
		return false
	}
	if o := split(s.ops); o != nil && !contains(o, e.Op) {
		return false
	}
	if t := split(s.tags); t != nil {
		ok := false
		for _, tag := range e.Tags {
			ok = ok || contains(t, tag)
		}
		if !ok {
			return false
		}
	}
	if ids := split(s.ids); ids != nil {
		ok := false
		for _, g := range ids {
			if m, _ := path.Match(g, e.ID); m || strings.HasPrefix(e.ID, strings.TrimSuffix(g, "*")) && strings.HasSuffix(g, "*") {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (s *selection) load() ([]*vector.Vector, error) {
	b, err := os.ReadFile(filepath.Join(s.vectors, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m vector.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	var out []*vector.Vector
	for _, e := range m.Vectors {
		if !s.match(e) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.vectors, filepath.FromSlash(e.Path)))
		if err != nil {
			return nil, err
		}
		var v vector.Vector
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Path, err)
		}
		out = append(out, &v)
	}
	return out, nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "run":
		os.Exit(run(os.Args[2:]))
	case "list":
		os.Exit(list(os.Args[2:]))
	default:
		usage()
	}
}

func list(args []string) int {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	sel := selFlags(fs)
	fs.Parse(args)
	vs, err := sel.load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, v := range vs {
		fmt.Printf("%-50s L%d %-6s %s\n", v.ID, v.Layer, v.Mode, v.Op)
	}
	return 0
}

// Result statuses.
const (
	Pass        = "pass"
	Fail        = "fail"
	Skip        = "skip"  // adapter does not support the op
	Error       = "error" // adapter crashed, timed out, or replied with an error
	Info        = "info"  // decoder_expectation unspecified: recorded, not judged
	unsupported = "unsupported"
)

// Mismatch describes the first stage that differs.
type Mismatch struct {
	Stage    string `json:"stage"`
	Detail   string `json:"detail"`
	Index    int    `json:"index"` // first differing bit or element; -1 if not applicable
	Expected any    `json:"expected,omitempty"`
	Got      any    `json:"got,omitempty"`
}

// Result is the outcome for one vector.
type Result struct {
	ID              string         `json:"id"`
	Layer           int            `json:"layer"`
	Mode            string         `json:"mode"`
	Op              string         `json:"op"`
	Status          string         `json:"status"`
	Message         string         `json:"message,omitempty"`
	FirstMismatch   *Mismatch      `json:"first_mismatch,omitempty"`
	StagesCompared  []string       `json:"stages_compared,omitempty"`
	StagesMissing   []string       `json:"stages_missing,omitempty"`
	Outputs         map[string]any `json:"outputs,omitempty"`
	ExpectationNote string         `json:"decoder_expectation,omitempty"`
}

type Report struct {
	Adapter        string          `json:"adapter"`
	Implementation string          `json:"implementation"`
	Version        string          `json:"version"`
	Started        string          `json:"started"`
	Summary        map[string]*Sum `json:"summary"`
	Results        []Result        `json:"results"`
}

type Sum struct {
	Pass, Fail, Skip, Error, Info int
}

func (s *Sum) add(status string) {
	switch status {
	case Pass:
		s.Pass++
	case Fail:
		s.Fail++
	case Skip:
		s.Skip++
	case Error:
		s.Error++
	case Info:
		s.Info++
	}
}

func run(args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	sel := selFlags(fs)
	adapter := fs.String("adapter", "", "adapter executable (required); extra arguments may follow after --")
	verbose := fs.Bool("v", false, "list every vector, not only failures")
	jsonOut := fs.String("json", "", "also write the report as JSON to this file")
	record := fs.String("record", "", "write the IDs of passing vectors to this cross-check file")
	jobs := fs.Int("j", runtime.NumCPU(), "vectors to run in parallel")
	timeout := fs.Duration("timeout", 20*time.Second, "time limit per vector")
	fs.Parse(args)
	if *adapter == "" {
		fmt.Fprintln(os.Stderr, "run: -adapter is required")
		return 2
	}
	adapterArgs := fs.Args()

	vs, err := sel.load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if len(vs) == 0 {
		fmt.Fprintln(os.Stderr, "no vectors selected")
		return 2
	}

	rep := Report{Adapter: *adapter, Started: time.Now().UTC().Format(time.RFC3339), Summary: map[string]*Sum{}}
	rep.Implementation, rep.Version = adapterInfo(*adapter, adapterArgs)

	results := make([]Result, len(vs))
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < max(1, *jobs); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				results[i] = runOne(*adapter, adapterArgs, vs[i], sel.vectors, *timeout)
			}
		}()
	}
	for i := range vs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].ID < results[j].ID })
	rep.Results = results

	total := &Sum{}
	for _, r := range results {
		k := fmt.Sprintf("layer %d", r.Layer)
		if rep.Summary[k] == nil {
			rep.Summary[k] = &Sum{}
		}
		rep.Summary[k].add(r.Status)
		total.add(r.Status)
	}
	rep.Summary["total"] = total

	printReport(os.Stdout, &rep, *verbose)

	if *jsonOut != "" {
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*jsonOut, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	if *record != "" {
		if err := writeRecord(*record, &rep); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	if total.Fail > 0 || total.Error > 0 {
		return 1
	}
	return 0
}

func adapterInfo(adapter string, args []string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, adapter, append(args, "-info")...).Output()
	if err != nil {
		return "unknown", "unknown"
	}
	var info struct{ Implementation, Version string }
	if json.Unmarshal(out, &info) != nil {
		return "unknown", "unknown"
	}
	return info.Implementation, info.Version
}

type adapterResponse struct {
	Outputs     map[string]any `json:"outputs"`
	Unsupported string         `json:"unsupported"`
	Error       string         `json:"error"`
}

func runOne(adapter string, args []string, v *vector.Vector, vectorsDir string, timeout time.Duration) Result {
	r := Result{ID: v.ID, Layer: v.Layer, Mode: v.Mode, Op: v.Op}
	inputs, outFile, err := prepareInputs(v, vectorsDir)
	if err != nil {
		r.Status, r.Message = Error, err.Error()
		return r
	}
	if outFile != "" {
		defer os.RemoveAll(filepath.Dir(outFile))
	}
	req, _ := json.Marshal(map[string]any{
		"protocol": protocolVersion, "id": v.ID, "op": v.Op, "mode": v.Mode, "inputs": inputs,
	})
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, adapter, args...)
	cmd.Stdin = bytes.NewReader(req)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		r.Status, r.Message = Error, "timed out"
		return r
	}
	if err != nil {
		r.Status, r.Message = Error, fmt.Sprintf("adapter failed: %v: %s", err, firstLine(stderr.String()))
		return r
	}
	var resp adapterResponse
	dec := json.NewDecoder(&stdout)
	if err := dec.Decode(&resp); err != nil {
		r.Status, r.Message = Error, "adapter output is not JSON: "+err.Error()
		return r
	}
	switch {
	case resp.Error != "":
		r.Status, r.Message = Error, "adapter error: "+resp.Error
		return r
	case resp.Unsupported != "":
		r.Status, r.Message = Skip, resp.Unsupported
		return r
	}
	if v.Op == "baseband_encode" {
		return judgeTransmitter(v, resp.Outputs, outFile, r)
	}
	return judge(v, resp.Outputs, r)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// judge compares outputs with the vector, stage by stage.
func judge(v *vector.Vector, outputs map[string]any, r Result) Result {
	if v.DecoderExpectation == "unspecified" {
		r.Status = Info
		r.Outputs = outputs
		r.ExpectationNote = "unspecified"
		r.Message = "decoder output recorded; the vector does not define a correct result"
		return r
	}
	if v.DecoderExpectation == "no_wrong_data" {
		return judgeNoWrongData(v, outputs, r)
	}
	for _, stage := range v.Stages {
		got, ok := outputs[stage]
		if !ok {
			r.StagesMissing = append(r.StagesMissing, stage)
			continue
		}
		r.StagesCompared = append(r.StagesCompared, stage)
		if r.FirstMismatch != nil {
			continue
		}
		if m := compare(stage, v.Expected[stage], got); m != nil {
			r.FirstMismatch = m
		}
	}
	var missingRequired []string
	for _, k := range v.Required {
		if contains(r.StagesMissing, k) {
			missingRequired = append(missingRequired, k)
		}
	}
	if (r.FirstMismatch != nil || len(missingRequired) > 0) && len(v.Alternatives) > 0 {
		for i, alt := range v.Alternatives {
			if matchesAll(alt, outputs) {
				r.Status = Pass
				r.FirstMismatch = nil
				r.Message = fmt.Sprintf("matched alternative %d", i+1)
				return r
			}
		}
	}
	switch {
	case r.FirstMismatch != nil:
		r.Status = Fail
		r.Message = fmt.Sprintf("first difference at stage %q: %s", r.FirstMismatch.Stage, r.FirstMismatch.Detail)
	case len(missingRequired) > 0:
		r.Status = Fail
		r.Message = "missing required output: " + strings.Join(missingRequired, ", ")
		r.Outputs = outputs
	default:
		r.Status = Pass
	}
	return r
}

// matchesAll reports whether every key of want is in got with an equal value.
func matchesAll(want, got map[string]any) bool {
	for k, w := range want {
		g, ok := got[k]
		if !ok || compare(k, w, g) != nil {
			return false
		}
	}
	return true
}

// compare returns nil if got equals want. Bit sequences are compared bit by
// bit, arrays element by element.
func compare(stage string, want, got any) *Mismatch {
	// Normalise both through JSON so types match (numbers become float64).
	want, got = norm(want), norm(got)
	// A vector that requires the input to be refused expects "rejected":
	// true. Adapters report a refusal as "rejected" with the reason, so any
	// non-empty reason (or true) matches.
	if stage == "rejected" && want == true {
		if s, ok := got.(string); (ok && s != "") || got == true {
			return nil
		}
		return &Mismatch{Stage: stage, Detail: "expected the input to be rejected", Index: -1, Expected: want, Got: got}
	}
	if wb, ok := asBits(want); ok {
		gb, ok := asBits(got)
		if !ok {
			return &Mismatch{Stage: stage, Detail: "expected a bit sequence", Index: -1, Expected: want, Got: got}
		}
		for i := 0; i < len(wb) && i < len(gb); i++ {
			if wb[i] != gb[i] {
				return &Mismatch{Stage: stage, Index: i, Expected: want, Got: got,
					Detail: fmt.Sprintf("bit %d differs (expected %d, got %d)", i, wb[i], gb[i])}
			}
		}
		if len(wb) != len(gb) {
			return &Mismatch{Stage: stage, Index: min(len(wb), len(gb)), Expected: want, Got: got,
				Detail: fmt.Sprintf("length differs: expected %d bits, got %d", len(wb), len(gb))}
		}
		return nil
	}
	if wa, ok := want.([]any); ok {
		ga, ok := got.([]any)
		if !ok {
			return &Mismatch{Stage: stage, Detail: "expected an array", Index: -1, Expected: want, Got: got}
		}
		for i := 0; i < len(wa) && i < len(ga); i++ {
			if !equalJSON(wa[i], ga[i]) {
				return &Mismatch{Stage: stage, Index: i, Expected: want, Got: got,
					Detail: fmt.Sprintf("element %d differs (expected %v, got %v)", i, wa[i], ga[i])}
			}
		}
		if len(wa) != len(ga) {
			return &Mismatch{Stage: stage, Index: min(len(wa), len(ga)), Expected: want, Got: got,
				Detail: fmt.Sprintf("length differs: expected %d, got %d", len(wa), len(ga))}
		}
		return nil
	}
	if !equalJSON(want, got) {
		return &Mismatch{Stage: stage, Index: -1, Expected: want, Got: got,
			Detail: fmt.Sprintf("expected %v, got %v", want, got)}
	}
	return nil
}

func norm(v any) any {
	b, _ := json.Marshal(v)
	var out any
	json.Unmarshal(b, &out)
	return out
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func asBits(v any) ([]byte, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	h, ok1 := m["hex"].(string)
	n, ok2 := m["bits"].(float64)
	if !ok1 || !ok2 || len(m) != 2 {
		return nil, false
	}
	b, err := vector.Bits{Hex: strings.ToLower(h), N: int(n)}.Unpack()
	if err != nil {
		return nil, false
	}
	return b, true
}

func printReport(w io.Writer, rep *Report, verbose bool) {
	fmt.Fprintf(w, "adapter: %s (%s %s)\n\n", rep.Adapter, rep.Implementation, rep.Version)
	for _, r := range rep.Results {
		if !verbose && (r.Status == Pass || r.Status == Skip || r.Status == Info) {
			continue
		}
		fmt.Fprintf(w, "%-5s %s", strings.ToUpper(r.Status), r.ID)
		if r.Message != "" {
			fmt.Fprintf(w, ": %s", r.Message)
		}
		fmt.Fprintln(w)
	}
	keys := make([]string, 0, len(rep.Summary))
	for k := range rep.Summary {
		if k != "total" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	keys = append(keys, "total")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%-9s %6s %6s %6s %6s %6s\n", "", "pass", "fail", "skip", "error", "info")
	for _, k := range keys {
		s := rep.Summary[k]
		fmt.Fprintf(w, "%-9s %6d %6d %6d %6d %6d\n", k, s.Pass, s.Fail, s.Skip, s.Error, s.Info)
	}
}

// writeRecord writes a cross-check file listing every passing vector. The
// generator reads these files to fill in cross_checked_with.
func writeRecord(file string, rep *Report) error {
	if rep.Implementation == "unknown" || rep.Version == "unknown" {
		return errors.New("record: the adapter did not report its implementation and version (-info)")
	}
	var matched []string
	for _, r := range rep.Results {
		if r.Status == Pass {
			matched = append(matched, r.ID)
		}
	}
	sort.Strings(matched)
	if matched == nil {
		matched = []string{}
	}
	b, _ := json.MarshalIndent(map[string]any{
		"implementation": rep.Implementation,
		"version":        rep.Version,
		"matched":        matched,
	}, "", "  ")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, append(b, '\n'), 0o644)
}
