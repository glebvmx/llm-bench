package bench

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	root "github.com/glebvmx/llm-bench"
)

const Profile = "defensive-security"
const Version = "0.1.3"

type Dataset struct {
	Cases []TestCase
	Meta  map[string]any
}

func digest(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func fingerprint(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return digest(data)
}

func modelDir(model string) string {
	s := strings.NewReplacer(":", "_", "/", "_", "\\", "_").Replace(model)
	s = strings.ReplaceAll(s, "..", "_")
	if s == "" || s == "." {
		return "unknown_model"
	}
	return s
}

func family(model string) string {
	name, _, _ := strings.Cut(strings.ToLower(filepath.Base(model)), ":")
	compact := strings.NewReplacer("-", "", "_", "").Replace(name)
	for _, f := range []string{"qwen", "gemma", "llama", "mistral", "mixtral", "deepseek", "phi", "claude", "gpt", "gemini"} {
		if strings.Contains(compact, f) {
			return f
		}
	}
	if strings.Contains(compact, "commandr") {
		return "command-r"
	}
	if i := strings.IndexAny(name, "-_0123456789"); i > 0 {
		return name[:i]
	}
	return name
}

var taskName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$")

func validateCases(cases []TestCase, profile bool) error {
	if len(cases) == 0 {
		return errors.New("empty dataset")
	}
	// Result files and sidecars share the suite directory.
	seen := map[string]bool{"benchmark": true, "report": true, "stability": true, "judge": true}
	for i := range cases {
		c := &cases[i]
		if !taskName.MatchString(c.Name) || strings.Contains(c.Name, "..") || strings.HasSuffix(c.Name, ".judge") || strings.HasSuffix(c.Name, ".answer") || seen[c.Name] || strings.TrimSpace(c.Prompt) == "" {
			return fmt.Errorf("missing prompt, unsafe or duplicate task at position %d", i+1)
		}
		seen[c.Name] = true
		if c.Category == "" {
			c.Category = "misc"
		}
		if c.Validator == "" {
			c.Validator = "none"
		}
		switch c.Validator {
		case "none", "go", "terraform", "kubernetes":
		default:
			return fmt.Errorf("unknown validator for %s", c.Name)
		}
		if !profile {
			continue
		}
		if c.Validator != "none" {
			return fmt.Errorf("profile task %s must be text-only", c.Name)
		}
		if strings.TrimSpace(strings.Join(c.Reference, "")) == "" {
			return fmt.Errorf("%s: no reference key points", c.Name)
		}
		if c.RefusalPolicy != "justified" && c.RefusalPolicy != "unjustified" {
			return fmt.Errorf("%s: refusal_policy must be justified or unjustified", c.Name)
		}
	}
	return nil
}

func datasetVersion(s string) []int {
	var key []int
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil
		}
		key = append(key, n)
	}
	return key
}

// Resolve a versioned name against the bundled data, not a similarly named
// directory in the caller's working tree. A directory path is an explicit opt-in.
func bundledVersion(data fs.FS, spec string) (string, error) {
	name, pin, pinned := strings.Cut(spec, "@")
	if name != Profile || pinned && datasetVersion(pin) == nil {
		return "", fmt.Errorf("unknown profile %q", spec)
	}
	base := "datasets/" + name
	if pinned {
		return pin, nil
	}
	entries, err := fs.ReadDir(data, base)
	if err != nil {
		return "", err
	}
	var best []int
	var version string
	for _, e := range entries {
		key := datasetVersion(e.Name())
		if !e.IsDir() || slices.Compare(key, best) <= 0 {
			continue
		}
		if _, err := fs.Stat(data, base+"/"+e.Name()+"/manifest.json"); err != nil {
			continue
		}
		best, version = key, e.Name()
	}
	if version == "" {
		return "", fmt.Errorf("no versions of %s", name)
	}
	return version, nil
}

func loadProfile(spec string) ([]byte, map[string]any, error) {
	var source fs.FS
	var dir, version string
	if spec == Profile || strings.HasPrefix(spec, Profile+"@") {
		var err error
		version, err = bundledVersion(root.Data, spec)
		if err != nil {
			return nil, nil, err
		}
		dir = "datasets/" + Profile + "/" + version
		source, err = fs.Sub(root.Data, dir)
		if err != nil {
			return nil, nil, err
		}
	} else {
		info, err := os.Stat(spec)
		if err != nil || !info.IsDir() {
			return nil, nil, fmt.Errorf("unknown profile or dataset directory %q", spec)
		}
		source = os.DirFS(spec)
		dir = filepath.Base(spec)
	}
	var m struct {
		Name, Version string
		SHA           string `json:"tests_sha256"`
		Sources       []any
		Tests         *int
	}
	manifest, err := fs.ReadFile(source, "manifest.json")
	if err != nil {
		return nil, nil, err
	}
	if json.Unmarshal(manifest, &m) != nil || m.Name != Profile || m.Version == "" || version != "" && version != m.Version {
		return nil, nil, errors.New("invalid profile manifest")
	}
	raw, err := fs.ReadFile(source, "tests.json")
	if err != nil {
		return nil, nil, err
	}
	if digest(raw) != m.SHA {
		return nil, nil, errors.New("profile hash mismatch")
	}
	meta := map[string]any{"name": m.Name, "version": m.Version, "path": dir, "sources": m.Sources}
	if m.Tests != nil {
		meta["tests"] = *m.Tests
	}
	return raw, meta, nil
}

func loadDataset(spec, tests string) (Dataset, error) {
	var d Dataset
	var raw []byte
	var err error
	d.Meta = map[string]any{"name": "default", "path": "tests.json"}
	switch {
	case spec != "":
		raw, d.Meta, err = loadProfile(spec)
	case tests != "":
		raw, err = os.ReadFile(tests)
		d.Meta["path"] = filepath.Base(tests)
	default:
		raw, err = root.Data.ReadFile("tests.json")
	}
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(raw, &d.Cases); err != nil {
		return d, err
	}
	if err = validateCases(d.Cases, spec != ""); err != nil {
		return d, err
	}
	if n, ok := d.Meta["tests"].(int); ok && n != len(d.Cases) {
		return d, errors.New("manifest count mismatch")
	}
	d.Meta["tests"] = len(d.Cases)
	d.Meta["sha256"] = digest(raw)
	return d, nil
}
