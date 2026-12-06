package vector

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const root = "../.."

func compile(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	s, err := c.Compile(filepath.Join(root, "schema", name))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func load(t *testing.T, p string) any {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	v, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return v
}

// TestVectorsMatchSchema validates every committed vector and the manifest.
func TestVectorsMatchSchema(t *testing.T) {
	vs := compile(t, "vector.schema.json")
	ms := compile(t, "manifest.schema.json")
	dir := filepath.Join(root, "vectors")

	man := load(t, filepath.Join(dir, "manifest.json"))
	if err := ms.Validate(man); err != nil {
		t.Fatalf("manifest.json: %v", err)
	}
	var m Manifest
	b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, e := range m.Vectors {
		listed[e.Path] = true
	}
	data := map[string]bool{}
	for _, f := range m.DataFiles {
		data[f.Path] = true
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Errorf("data file %s: %v", f.Path, err)
			continue
		}
		if len(b) != f.Bytes || fmt.Sprintf("%x", sha256.Sum256(b)) != f.SHA256 {
			t.Errorf("data file %s: size or hash does not match the manifest", f.Path)
		}
	}

	n := 0
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Base(p) == "manifest.json" || filepath.Base(p) == "LICENSE" {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if data[rel] {
			return nil
		}
		if !strings.HasSuffix(p, ".json") {
			t.Errorf("%s is neither a vector nor a listed data file", rel)
			return nil
		}
		n++
		if !listed[rel] {
			t.Errorf("%s is not in manifest.json", rel)
		}
		if err := vs.Validate(load(t, p)); err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		var v Vector
		raw, _ := os.ReadFile(p)
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if v.Path() != rel {
			t.Errorf("%s: id %s does not match path", rel, v.ID)
		}
		if err := v.Validate(); err != nil {
			t.Error(err)
		}
		if f, ok := v.Inputs["samples_file"].(string); ok && !data[f] {
			t.Errorf("%s: samples_file %s is not a listed data file", rel, f)
		}
		checkBits(t, rel, v.Inputs)
		checkBits(t, rel, v.Expected)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != m.Count || n != len(m.Vectors) {
		t.Errorf("%d vector files, manifest count %d, manifest lists %d", n, m.Count, len(m.Vectors))
	}
}

// checkBits verifies every bits object has a consistent length and zero padding.
func checkBits(t *testing.T, name string, vals map[string]any) {
	for k, v := range vals {
		obj, ok := v.(map[string]any)
		if !ok {
			continue
		}
		h, _ := obj["hex"].(string)
		n, _ := obj["bits"].(float64)
		if _, err := (Bits{Hex: h, N: int(n)}).Unpack(); err != nil {
			t.Errorf("%s: %s: %v", name, k, err)
		}
	}
}
