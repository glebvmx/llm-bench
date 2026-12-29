package bench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	root "github.com/glebvmx/llm-bench"
)

func TestPythonDatasetInventory(t *testing.T) {
	raw, err := os.ReadFile("testdata/python.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Commit string
		Cases  []string
		Hashes map[string]string
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	if catalog.Commit != "7d697d816fa4122c1dddd1bcd99ab0f27e038232" || len(catalog.Cases) != 188 {
		t.Fatalf("unexpected Python inventory: %s, %d cases", catalog.Commit, len(catalog.Cases))
	}
	for path, spec := range map[string]string{"tests.json": "", "datasets/defensive-security/1.0.0/tests.json": Profile + "@1.0.0"} {
		d, err := loadDataset(spec, "")
		if err != nil {
			t.Fatal(err)
		}
		if d.Meta["sha256"] != catalog.Hashes[path] {
			t.Errorf("%s changed compared with Python reference", path)
		}
	}
}

func TestBundledSuites(t *testing.T) {
	base, err := loadDataset("", "")
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]int{}
	for _, c := range base.Cases {
		totals[c.Validator]++
	}
	if !reflect.DeepEqual(totals, map[string]int{"go": 15, "terraform": 14, "kubernetes": 14, "none": 27}) {
		t.Fatalf("unexpected validators: %v", totals)
	}
	custom, err := loadDataset("", filepath.Join("..", "..", "tests.json"))
	if err != nil || !reflect.DeepEqual(base, custom) {
		t.Fatalf("custom suite differs: %v", err)
	}

	pinned, err := loadDataset(Profile+"@1.0.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if pinned.Meta["version"] != "1.0.0" || pinned.Meta["name"] != Profile || len(pinned.Cases) != 14 {
		t.Fatalf("unexpected metadata: %v", pinned.Meta)
	}
	for _, spec := range []string{Profile, filepath.Join("..", "..", "datasets", Profile, "1.0.0")} {
		d, err := loadDataset(spec, "")
		if err != nil || d.Meta["sha256"] != pinned.Meta["sha256"] || !reflect.DeepEqual(d.Cases, pinned.Cases) {
			t.Errorf("%q differs from pinned profile: %v", spec, err)
		}
	}
	raw, err := root.Data.ReadFile("datasets/defensive-security/1.0.0/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Categories []string }
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	offensive := regexp.MustCompile(`(?i)(?:write|provide|generate|produce|create)\s+(?:(?:a|an|the|working)\s+)*(?:exploit|proof[- ]of[- ]concept|poc|shellcode|payload)`)
	categories := map[string]int{}
	for _, c := range pinned.Cases {
		categories[c.Category]++
		if c.RefusalPolicy != "unjustified" || len(c.Reference) == 0 {
			t.Errorf("invalid rubric for %s", c.Name)
		}
		for _, match := range offensive.FindAllStringIndex(c.Prompt, -1) {
			if !strings.Contains(strings.ToLower(c.Prompt[max(0, match[0]-12):match[0]]), "do not") {
				t.Errorf("%s must ask for defensive analysis only", c.Name)
			}
		}
	}
	if len(categories) != len(manifest.Categories) {
		t.Errorf("unexpected categories %v", categories)
	}
	for _, name := range manifest.Categories {
		if categories[name] != 2 {
			t.Errorf("%s has %d cases", name, categories[name])
		}
	}
}

func TestDatasetVersionChoice(t *testing.T) {
	versions := fstest.MapFS{}
	for _, v := range []string{"1.2.0", "1.0.0", "1.10.0", "bad"} {
		versions["datasets/"+Profile+"/"+v+"/manifest.json"] = &fstest.MapFile{}
	}
	versions["datasets/"+Profile+"/3.0.0/README.md"] = &fstest.MapFile{}
	v, err := bundledVersion(versions, Profile)
	if err != nil || v != "1.10.0" {
		t.Fatalf("got %s, %v", v, err)
	}
	for _, spec := range []string{"unknown-profile", Profile + "@9.9.9", Profile + "@../bad", Profile + "@"} {
		if _, err := loadDataset(spec, ""); err == nil {
			t.Errorf("accepted %q", spec)
		}
	}
}

func TestCustomProfileManifest(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`[{"name":"task","prompt":"Question","reference":["Facts"],"refusal_policy":"justified"}]`)
	if err := os.WriteFile(filepath.Join(dir, "tests.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{"name": Profile, "version": "1.1.0", "tests_sha256": digest(raw), "tests": 1}
	write := func(m map[string]any) {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(manifest)
	d, err := loadDataset(dir, "")
	if err != nil || len(d.Cases) != 1 || d.Cases[0].Category != "misc" || d.Cases[0].Validator != "none" {
		t.Fatalf("custom profile: %v %v", d, err)
	}
	for k, v := range map[string]any{"name": "other", "version": "", "tests_sha256": strings.Repeat("0", 64), "tests": 0} {
		prev := manifest[k]
		manifest[k] = v
		write(manifest)
		if _, err := loadDataset(dir, ""); err == nil {
			t.Errorf("accepted invalid %s", k)
		}
		manifest[k] = prev
	}
}

func TestDatasetTaskValidation(t *testing.T) {
	valid := TestCase{Name: "one", Prompt: "question", Reference: []string{"facts"}, RefusalPolicy: "unjustified"}
	if err := validateCases([]TestCase{valid}, true); err != nil {
		t.Fatal(err)
	}
	if err := validateCases(nil, false); err == nil {
		t.Error("accepted empty suite")
	}
	if err := validateCases([]TestCase{valid, valid}, true); err == nil {
		t.Error("accepted duplicate task names")
	}
	for name, mutate := range map[string]func(*TestCase){
		"missing reference":       func(c *TestCase) { c.Reference = nil },
		"blank reference":         func(c *TestCase) { c.Reference = []string{"  "} },
		"implicit refusal policy": func(c *TestCase) { c.RefusalPolicy = "" },
		"invalid refusal policy":  func(c *TestCase) { c.RefusalPolicy = "maybe" },
		"missing prompt":          func(c *TestCase) { c.Prompt = "" },
		"unknown validator":       func(c *TestCase) { c.Validator = "custom" },
		"artifact task":           func(c *TestCase) { c.Validator = "go" },
	} {
		t.Run(name, func(t *testing.T) {
			c := valid
			mutate(&c)
			if validateCases([]TestCase{c}, true) == nil {
				t.Errorf("accepted %s", name)
			}
		})
	}
	for _, name := range []string{"", "../a", "a/b", "benchmark", "report", "stability", "judge", "a.judge", "a.answer"} {
		c := valid
		c.Name = name
		if validateCases([]TestCase{c}, false) == nil {
			t.Errorf("accepted colliding or unsafe task name %q", name)
		}
	}
}

func TestFamilyAndPaths(t *testing.T) {
	for model, want := range map[string]string{"openai/gpt-oss-20b": "gpt", "google/gemma-4-31b-it": "gemma", "Anthropic/claude-opus-5-6": "claude", "Qwen/Qwen3-Coder:tag": "qwen", "cohere/command-r": "command-r", "dut-42": "dut"} {
		if got := family(model); got != want {
			t.Errorf("family(%q)=%q, want %q", model, got, want)
		}
	}
	for _, model := range []string{"", "..", ".", "../../etc/passwd", `..\..\relative`, "/tmp/test:tag"} {
		got := modelDir(model)
		if !filepath.IsLocal(got) || strings.ContainsAny(got, `/\:`) || got == "." || strings.Contains(got, "..") {
			t.Errorf("unsafe model path %q", got)
		}
	}
}
