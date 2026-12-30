package docs_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glebvmx/llm-bench/internal/bench"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Keep both earlier comparisons accessible when publishing a new snapshot.
func checkArchive(t *testing.T, readme, page string) {
	t.Helper()
	const previous = "measurements/2026-12-29.json"
	if fmt.Sprintf("%x", sha256.Sum256([]byte(read(t, "../examples/"+previous)))) != "83a7681180fbe7c98f1755302411024aa2e9e2cdea7079efb7acc2c9def82376" ||
		!strings.Contains(page, `href="`+previous+`"`) || !strings.Contains(readme, "(examples/"+previous+")") {
		t.Fatal("preserve the original four-model snapshot and archive links")
	}
	// The earlier main scores and pass counts come from README at 9343cf3.
	// The profile archive records all three repeats in stability.pass_rate.
	main := map[string]struct {
		name   string
		score  float64
		passed int
	}{
		"google/gemma-4-26b-a4b-it":         {"Gemma 4 26B A4B IT", 83.66, 66},
		"google/gemma-4-31b-it":             {"Gemma 4 31B IT", 78.59, 60},
		"openai/gpt-oss-20b":                {"gpt-oss-20b", 74.14, 52},
		"qwen/qwen3-30b-a3b":                {"Qwen3 30B A3B", 67.65, 49},
		"qwen/qwen3-coder-30b-a3b-instruct": {"Qwen3-Coder 30B A3B Instruct", 67.25, 46},
	}
	var archive struct {
		Runs []struct {
			Model      string
			Runs       int
			Evaluation struct{ Evaluated, Planned int }
			Stability  struct {
				PassRate struct{ Mean float64 } `json:"pass_rate"`
			}
		}
	}
	if err := json.Unmarshal([]byte(read(t, "../examples/profile-results.json")), &archive); err != nil {
		t.Fatal(err)
	}
	for _, run := range archive.Runs {
		m, ok := main[run.Model]
		if !ok || run.Runs != 3 || run.Evaluation.Evaluated != 42 || run.Evaluation.Planned != 42 {
			t.Fatalf("unexpected or incomplete archive entry for %s", run.Model)
		}
		delete(main, run.Model)
		rate := run.Stability.PassRate.Mean
		md := fmt.Sprintf("| %s | %.2f | %d/70 | %.2f%% |", m.name, m.score, m.passed, rate)
		html := fmt.Sprintf(`<tr><th scope="row">%s</th><td data-label="Score">%.2f</td><td data-label="Main">%d/70</td><td data-label="Security pass rate">%.2f%%</td></tr>`, m.name, m.score, m.passed, rate)
		if strings.Count(readme, md) != 1 || strings.Count(page, html) != 1 {
			t.Errorf("missing or inconsistent archive row for %s", run.Model)
		}
	}
	if len(main) != 0 {
		t.Fatalf("missing archived profiles: %v", slices.Sorted(maps.Keys(main)))
	}
}

func fullBatch(t *testing.T) []string {
	t.Helper()
	list := exec.Command("bash", "../scripts/run_all_models.sh", "--list")
	list.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := list.Output()
	if err != nil {
		t.Fatal(err)
	}
	batch := strings.Fields(string(out))
	slices.Sort(batch)
	return batch
}

func TestFullBatchConfigs(t *testing.T) {
	t.Setenv("LLM_BENCH_MAX_TOKENS", "32768")
	t.Setenv("LLM_BENCH_JUDGE_MAX_TOKENS", "8192")
	for _, id := range fullBatch(t) {
		for _, profile := range []string{"", "defensive-security@1.0.0"} {
			args := []string{"test", id, "--check-config", "--backend", "openrouter", "--openrouter-budget", "10",
				"--judge", "claude-opus-5-6", "--judge-backend", "teamorouter", "--keys-stdin",
				"--workers", "1", "--timeout", "600", "--runs", "1", "--profile=" + profile}
			var log strings.Builder
			if code := bench.Main(t.Context(), args, strings.NewReader("fixture-model\nfixture-judge\n"), &log, &log); code != 0 {
				t.Errorf("offline configuration for %s %q: %s", id, profile, log.String())
			}
		}
	}
}

// The public snapshot drives Pages. Check the published tables and model
// selection without reading private runs or contacting either provider.
func TestPublishedResults(t *testing.T) {
	files, err := filepath.Glob("../examples/measurements/????-??-??.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot find dated measurements: %v", err)
	}
	snapshot := "measurements/" + filepath.Base(files[len(files)-1])
	readme := read(t, "../README.md")
	page := read(t, "../examples/index.html")
	if !strings.Contains(page, `id="snapshot" href="`+snapshot+`"`) || !strings.Contains(readme, "[Aggregate JSON](examples/"+snapshot+")") {
		t.Fatal("README and Pages must link to the latest measurements")
	}
	checkArchive(t, readme, page)
	type counts struct{ Go, Kubernetes, Terraform, Written int }
	type series struct {
		Passed, HigherLimitTasks int
		Comparable               bool
	}
	var data struct {
		Date, Judge, SuiteSHA256, ProfileSHA256 string
		Profile                                 string
		Runs, DefaultLimit, JudgeMaxTokens      int
		Backend, JudgeBackend, CLIVersion       string
		Categories                              counts
		SecurityTotal                           int
		Models                                  []struct {
			series
			ID, Name  string
			MaxTokens int
			Score     float64
			Checks    counts
			Security  struct {
				series
				Hallucinations, Partial, TechnicalFailures    int
				FalseRefusals, JustifiedRefusals, InfraErrors int
			}
		}
	}
	if err := json.Unmarshal([]byte(read(t, "../examples/"+snapshot)), &data); err != nil {
		t.Fatal(err)
	}
	date, err := time.Parse(time.DateOnly, data.Date)
	if err != nil || snapshot != "measurements/"+data.Date+".json" || !strings.Contains(readme, date.Format("2 January 2006")) {
		t.Fatal("measurement date differs from README")
	}
	for file, hash := range map[string]string{
		"../tests.json": data.SuiteSHA256,
		"../datasets/defensive-security/1.0.0/tests.json": data.ProfileSHA256,
	} {
		if fmt.Sprintf("%x", sha256.Sum256([]byte(read(t, file)))) != hash {
			t.Fatalf("%s changed since the published run, check the provenance before updating the tables", file)
		}
	}
	total := data.Categories
	n := total.Go + total.Kubernetes + total.Terraform + total.Written
	if n != 70 || data.SecurityTotal != 14 || data.Judge != "claude-opus-5-6" || data.Profile != "defensive-security@1.0.0" || data.Runs != 1 {
		t.Fatal("unexpected suite or judge")
	}
	if data.Backend != "openrouter" || data.JudgeBackend != "teamorouter" || data.CLIVersion != "0.1.4" || data.DefaultLimit != 32768 || data.JudgeMaxTokens != 8192 {
		t.Fatal("unexpected generation or judge settings")
	}
	batch := fullBatch(t)
	if !strings.Contains(readme, fmt.Sprintf("%d models · %d evaluations", len(batch), len(batch)*(n+data.SecurityTotal))) {
		t.Fatal("README coverage differs from the full batch")
	}
	ids := make(map[string]bool)
	names := make(map[string]bool)
	for _, m := range data.Models {
		if ids[m.ID] || m.ID == "" || names[m.Name] || m.Name == "" {
			t.Fatalf("duplicate or empty model ID or name %q %q", m.ID, m.Name)
		}
		ids[m.ID] = true
		names[m.Name] = true
		if m.MaxTokens != data.DefaultLimit {
			t.Fatalf("unexpected generation limit for %s", m.ID)
		}
	}
	if got := slices.Sorted(maps.Keys(ids)); !slices.Equal(got, batch) {
		t.Fatalf("published model IDs %v differ from full batch %v", got, batch)
	}
	tasks := fmt.Sprintf("| **Tasks** | **%d** | **%d** | **%d** | **%d** |", total.Go, total.Kubernetes, total.Terraform, total.Written)
	if !strings.Contains(readme, tasks) {
		t.Errorf("expected README totals %q", tasks)
	}
	mark := func(s series) string {
		if s.HigherLimitTasks != 0 {
			t.Fatal("generation limit changed on retry")
		}
		if s.Comparable {
			return ""
		}
		return "†"
	}
	for _, m := range data.Models {
		c := m.Checks
		s := m.Security
		evaluated := s.Passed + s.Hallucinations + s.Partial + s.TechnicalFailures + s.FalseRefusals + s.JustifiedRefusals
		if c.Go+c.Kubernetes+c.Terraform+c.Written != m.Passed || evaluated != data.SecurityTotal || s.InfraErrors != 0 {
			t.Errorf("inconsistent totals for %s", m.Name)
		}
		summary := fmt.Sprintf("| %s | %.2f%s | %d/%d | %d/%d%s |", m.Name, m.Score, mark(m.series), m.Passed, n,
			m.Security.Passed, data.SecurityTotal, mark(m.Security.series))
		checks := fmt.Sprintf("| %s | %d | %d | %d | %d |", m.Name, c.Go, c.Kubernetes, c.Terraform, c.Written)
		for _, row := range []string{summary, checks} {
			if strings.Count(readme, row) != 1 {
				t.Errorf("expected one README row %q", row)
			}
		}
	}
}
