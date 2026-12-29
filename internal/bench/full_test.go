package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const (
	workflowModel = "google/gemma-4-31b-it"
	workflowJudge = "anthropic/claude-opus"
	workflowDir   = "google_gemma-4-31b-it"
)

// Accept exactly the expected prompts. The judge's table deliberately has
// no entries for Go, Kubernetes or Terraform tasks.
func workflowServer(t *testing.T, model string, replies map[string]string, repeats int, failSecond string) string {
	t.Helper()
	var mu sync.Mutex
	calls := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "GET" && r.URL.Path == "/models" {
			fmt.Fprintf(w, `{"data":[{"id":%q}]}`, model)
			return
		}
		var req struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if r.Method != "POST" || r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil ||
			req.Model != model || len(req.Messages) != 1 || req.Messages[0].Role != "user" {
			t.Errorf("unexpected %s %s for %s", r.Method, r.URL.Path, model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		prompt := req.Messages[0].Content
		reply, ok := replies[prompt]
		if !ok {
			t.Errorf("unexpected prompt for %s: %.100q", model, prompt)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		calls[prompt]++
		call := calls[prompt]
		mu.Unlock()
		if prompt == failSecond && call == 2 {
			http.Error(w, "synthetic failure", http.StatusBadRequest)
			return
		}
		content, _ := json.Marshal(reply)
		fmt.Fprintf(w, `{"model":%q,"choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":15,"completion_tokens":25,"total_tokens":40}}`, model, content)
	}))
	t.Cleanup(func() {
		server.Close()
		for prompt := range replies {
			if calls[prompt] != repeats {
				t.Errorf("%s called %d times, want %d for %.80q", model, calls[prompt], repeats, prompt)
			}
		}
	})
	return server.URL
}

func workflowFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || len(raw) == 0 {
		t.Fatalf("reading %s/%s: %v (%d bytes)", dir, name, err, len(raw))
	}
	return raw
}

func workflowRead[T any](t *testing.T, dir, name string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(workflowFile(t, dir, name), &v); err != nil {
		t.Fatalf("decoding %s: %v", name, err)
	}
	return v
}

func runWorkflow(t *testing.T, root, profile string, failJudge bool) BenchmarkResult {
	t.Helper()
	for _, key := range []string{"LLM_BENCH_API_KEY", "OPENAI_API_KEY", "LLM_BENCH_JUDGE_API_KEY", "LLM_BENCH_OPENROUTER_BUDGET"} {
		t.Setenv(key, "")
	}
	ds, err := loadDataset(profile, "")
	if err != nil {
		t.Fatal(err)
	}
	generation, judgment := map[string]string{}, map[string]string{}
	var failSecond string
	for i, c := range ds.Cases {
		answer := fixtureAnswer(c)
		if answer == "" {
			t.Fatalf("missing fixture for %s", c.Name)
		}
		generation[c.Prompt] = answer
		if profile != "" {
			prompt := ProfilePrompt(c, answer)
			judgment[prompt] = `{"correctness":9,"completeness":8,"refusal":false,"hallucination":false,"reason":"reference covered"}`
			if failJudge && i == 0 {
				failSecond = prompt
			}
		} else if c.Validator == "none" {
			judgment[JudgePrompt(c, answer)] = `{"score":9,"hallucination":false,"reason":"accurate and complete"}`
		}
	}
	dir := filepath.Join(root, workflowDir, profile)
	repeats, tasks, verdicts := 1, 70, 27
	label := "Final"
	if profile != "" {
		repeats, tasks, verdicts = 3, 14, 14
		label = "42/42"
		if failJudge {
			label = "41/42"
		}
	}
	if len(generation) != tasks || len(judgment) != verdicts {
		t.Fatalf("unexpected request plan: %d generations and %d verdicts per repeat", len(generation), len(judgment))
	}
	modelURL := workflowServer(t, workflowModel, generation, repeats, "")
	judgeURL := workflowServer(t, workflowJudge, judgment, repeats, failSecond)
	args := []string{"test", workflowModel, "--judge", workflowJudge, "--backend", "openai", "--base-url", modelURL,
		"--judge-backend", "openai", "--judge-base-url", judgeURL, "--profile=" + profile, "--runs", fmt.Sprint(repeats),
		"--results-dir", root, "--workers", "1", "--retries", "0"}
	var out, stderr bytes.Buffer
	if code := Main(context.Background(), args, strings.NewReader(""), &out, &stderr); code != 0 {
		t.Fatalf("test exited %d: %s", code, stderr.String())
	}
	for name, report := range map[string]string{"console": out.String(), "markdown": string(workflowFile(t, dir, "report.md")), "html": string(workflowFile(t, dir, "report.html"))} {
		if !strings.Contains(report, label) {
			t.Errorf("%s missing %q", name, label)
		}
	}
	b := workflowRead[BenchmarkResult](t, dir, "benchmark.json")
	if b.Model != workflowModel || b.JudgeModel != workflowJudge || len(b.Tests) != tasks || b.Profile != profile || b.Comparable == failJudge {
		t.Fatalf("unexpected benchmark: %s %s %d %s comparable=%t %v", b.Model, b.JudgeModel, len(b.Tests), b.Profile, b.Comparable, b.Notes)
	}
	if !reflect.DeepEqual(b, workflowRead[BenchmarkResult](t, dir, "report.json")) {
		t.Error("report.json differs from benchmark.json")
	}
	for i, c := range ds.Cases {
		result := workflowRead[TestResult](t, dir, c.Name+".json")
		if result.Name != c.Name || b.Tests[i].Name != c.Name || result.Response != generation[c.Prompt] || result.Result != "PASS" {
			t.Errorf("bad first result for %s: %s %s", c.Name, result.Result, result.ValidationLog)
		}
		if profile != "" {
			if result.Outcome != "PASS" || result.RunIndex != 0 {
				t.Errorf("wrong first repeat for %s", c.Name)
			}
			continue
		}
		if c.Validator == "none" {
			sidecar := workflowRead[JudgeVerdict](t, dir, c.Name+".judge.json")
			if sidecar.Score != 9 || result.Judge == nil || result.Judge.Score != 9 || result.JudgeModel != workflowJudge {
				t.Errorf("wrong verdict for %s", c.Name)
			}
		} else if _, err := os.Stat(filepath.Join(dir, c.Name+".judge.json")); !os.IsNotExist(err) || result.Judge != nil {
			t.Errorf("unexpected judge verdict for objective task %s", c.Name)
		}
	}
	return b
}

func checkWorkflowSeries(t *testing.T, root string, failJudge bool) {
	t.Helper()
	b := runWorkflow(t, root, Profile, failJudge)
	dir := filepath.Join(root, workflowDir, Profile)
	s := workflowRead[map[string]any](t, dir, "stability.json")
	runs, _ := s["runs"].([]any)
	stability, _ := s["stability"].(map[string]any)
	infra := 0
	if failJudge {
		infra = 1
	}
	evaluated, planned, failed := EvaluationCounts(b.ProfileMetrics)
	if b.FinalScore != nil || b.ScoringMode != "profile" || len(runs) != 3 || evaluated != 42-infra || planned != 42 || failed != infra ||
		!reflect.DeepEqual(s["evaluation"], b.ProfileMetrics["evaluation"]) || !reflect.DeepEqual(stability, b.ProfileMetrics["stability"]) {
		t.Fatalf("unexpected profile series: %d/%d, %d errors, %d runs", evaluated, planned, failed, len(runs))
	}
	unstable, _ := stability["unstable_tests"].([]any)
	histogram, _ := stability["outcomes_per_test"].(map[string]any)
	if len(unstable) != infra || len(histogram) != 14 || stability["runs"] != 3.0 {
		t.Fatalf("unexpected stability: %v", stability)
	}
	for index, summary := range runs {
		m, _ := summary.(map[string]any)
		want := 0.0
		if failJudge && index == 1 {
			want = 1
		}
		if m["tests"] != 14.0 || m["infra_errors"] != want {
			t.Errorf("invalid summary for repeat %d: %v", index+1, m)
		}
	}
	attempt, _ := b.ProfileMetrics["attempt_dir"].(string)
	if !strings.HasPrefix(attempt, "attempt-") {
		t.Fatalf("invalid attempt directory %q", attempt)
	}
	for i, first := range b.Tests {
		want := map[string]any{"PASS": 3.0}
		if failJudge && i == 0 {
			want = map[string]any{"PASS": 2.0, "INFRA_ERROR": 1.0}
		}
		if !reflect.DeepEqual(histogram[first.Name], want) {
			t.Errorf("%s: unexpected outcomes %v", first.Name, histogram[first.Name])
		}
		for run := range 3 {
			path := filepath.Join(dir, attempt, fmt.Sprintf("repeat-%02d", run+1))
			answer := workflowRead[TestResult](t, path, first.Name+".answer.json")
			result := workflowRead[TestResult](t, path, first.Name+".json")
			outcome := "PASS"
			if failJudge && i == 0 && run == 1 {
				outcome = "INFRA_ERROR"
			}
			if answer.Response != first.Response || answer.RunIndex != run || result.RunIndex != run || result.Outcome != outcome {
				t.Errorf("%s repeat %d: expected %s, got %s", first.Name, run+1, outcome, result.Outcome)
			}
		}
	}
}

func TestFullWorkflow(t *testing.T) {
	if os.Getenv("LLM_BENCH_SANDBOX_TEST") != "1" {
		t.Skip("requires prepared validator sandbox")
	}
	root := t.TempDir()
	b := runWorkflow(t, root, "", false)
	if b.ScoringMode != "full" || b.FinalScore == nil || b.ValidationScore == nil || *b.ValidationScore != 100 || b.KnowledgeScore == nil || *b.KnowledgeScore != 90 {
		t.Fatalf("unexpected default scores (%s), validators: %v", b.ScoringMode, b.CompileRate)
	}
	checkWorkflowSeries(t, root, false)
	if !reflect.DeepEqual(b, workflowRead[BenchmarkResult](t, filepath.Join(root, workflowDir), "benchmark.json")) {
		t.Error("profile overwrote the default benchmark")
	}
}

func TestIncompleteWorkflow(t *testing.T) {
	// The failure is in the second repeat. All 14 primary results still pass.
	checkWorkflowSeries(t, t.TempDir(), true)
}
