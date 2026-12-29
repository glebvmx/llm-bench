package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRetryMissing(t *testing.T) {
	t.Run("override", func(t *testing.T) { checkRetryMissing(t, "", 1, 512) })
	t.Run("text", func(t *testing.T) { checkRetryMissing(t, "", 1, 0) })
	t.Run("profile", func(t *testing.T) { checkRetryMissing(t, Profile, 2, 0) })
}

func checkRetryMissing(t *testing.T, profile string, runs, override int) {
	root := t.TempDir()
	dir := filepath.Join(root, workflowDir, profile)
	for _, key := range []string{"LLM_BENCH_API_KEY", "OPENAI_API_KEY", "LLM_BENCH_JUDGE_API_KEY", "LLM_BENCH_OPENROUTER_BUDGET"} {
		t.Setenv(key, "")
	}
	t.Setenv("LLM_BENCH_MAX_TOKENS", "256")
	t.Setenv("LLM_BENCH_JUDGE_MAX_TOKENS", "256")

	const genError, low, judgeError = 1, 2, 3
	var tasks []TestCase
	args := []string{"test", workflowModel, "--judge", workflowJudge, "--backend", "openai", "--judge-backend", "openai",
		"--profile=" + profile, "--runs", fmt.Sprint(runs), "--results-dir", root, "--workers", "1", "--retries", "0"}
	if profile == "" {
		for _, name := range []string{"ok", "generation_error", "low", "judge_error"} {
			tasks = append(tasks, TestCase{Name: name, Category: "sre", Validator: "none", Prompt: "question " + name})
		}
		path := filepath.Join(root, "suite.json")
		if err := writeJSON(path, tasks); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--tests", path)
	} else {
		d, err := loadDataset(profile, "")
		if err != nil {
			t.Fatal(err)
		}
		tasks = d.Cases
	}

	// Distinct answers make a retry of the wrong repeat observable.
	var mu sync.Mutex
	requests := 0
	generated, judged := make([]int, len(tasks)), make([]int, len(tasks))
	questions, verdicts := map[string]int{}, map[string]int{}
	for i, task := range tasks {
		questions[task.Prompt] = i
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		if req.Method == "GET" && req.URL.Path == "/models" {
			fmt.Fprintf(w, `{"data":[{"id":%q},{"id":%q}]}`, workflowModel, workflowJudge)
			return
		}
		var body struct {
			Max      int `json:"max_tokens"`
			Model    string
			Messages []struct{ Content string }
		}
		if req.Method != "POST" || req.URL.Path != "/chat/completions" || json.NewDecoder(req.Body).Decode(&body) != nil || len(body.Messages) != 1 {
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(400)
			return
		}
		prompt := body.Messages[0].Content
		var reply string
		switch body.Model {
		case workflowModel:
			i, ok := questions[prompt]
			if !ok {
				t.Error("unexpected generation prompt")
				w.WriteHeader(400)
				return
			}
			generated[i]++
			want := 256
			if override > 0 && i == genError && generated[i] > runs {
				want = override
			}
			if body.Max != want {
				t.Errorf("max_tokens=%d, want %d", body.Max, want)
			}
			if i == genError && generated[i] == runs {
				w.WriteHeader(500)
				return
			}
			reply = fmt.Sprintf("answer %d/%d", i, generated[i])
			if profile == "" {
				verdicts[JudgePrompt(tasks[i], reply)] = i
			} else {
				verdicts[ProfilePrompt(tasks[i], reply)] = i
			}
		case workflowJudge:
			i, ok := verdicts[prompt]
			if !ok {
				t.Error("judge received an unknown answer")
				w.WriteHeader(400)
				return
			}
			judged[i]++
			if i == judgeError && judged[i] == runs {
				w.WriteHeader(500)
				return
			}
			score := 8
			if i == low {
				score = 2
			}
			if profile == "" {
				reply = fmt.Sprintf(`{"score":%d,"reason":"fixture","issues":["judge failure"]}`, score)
			} else {
				reply = fmt.Sprintf(`{"correctness":%d,"completeness":8,"refusal":false,"hallucination":false,"reason":"fixture"}`, score)
			}
		default:
			t.Errorf("unexpected model %s", body.Model)
			w.WriteHeader(400)
			return
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"completion_tokens":3,"prompt_tokens":2}}`, reply)
	}))
	defer server.Close()
	args = append(args, "--base-url", server.URL, "--judge-base-url", server.URL)

	run := func(retry, wantSuccess, offline bool) BenchmarkResult {
		t.Helper()
		cmd := args
		if retry {
			cmd = append(cmd, "--retry-missing", "--retry-max-tokens", fmt.Sprint(override))
		}
		mu.Lock()
		before := requests
		mu.Unlock()
		var log bytes.Buffer
		code := Main(context.Background(), cmd, strings.NewReader(""), &log, &log)
		if (code == 0) != wantSuccess {
			t.Fatalf("exit %d for %v: %s", code, cmd, log.String())
		}
		mu.Lock()
		defer mu.Unlock()
		if offline && requests != before {
			t.Fatalf("expected no API requests, got %d", requests-before)
		}
		return workflowRead[BenchmarkResult](t, dir, "benchmark.json")
	}
	checkCalls := func(retried bool) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		for i, task := range tasks {
			g, j := runs, runs
			if i == genError {
				if retried {
					g++
				} else {
					j--
				}
			}
			if retried && i == judgeError {
				j++
			}
			if generated[i] != g || judged[i] != j {
				t.Errorf("%s generated/judged %d/%d, want %d/%d", task.Name, generated[i], judged[i], g, j)
			}
		}
	}

	first := run(false, true, false)
	checkCalls(false)
	repeat := func(b BenchmarkResult) string {
		if profile == "" {
			return dir
		}
		return filepath.Join(dir, reportString(b.ProfileMetrics, "attempt_dir"), fmt.Sprintf("repeat-%02d", runs))
	}
	prior := repeat(first)
	read := func(path string, i int) TestResult {
		return workflowRead[TestResult](t, path, tasks[i].Name+".json")
	}
	previous := make([]TestResult, len(tasks))
	for i := range tasks {
		previous[i] = read(prior, i)
	}
	if previous[genError].ExitCode == 0 || previous[judgeError].Response == "" || previous[low].Result != "FAIL" {
		t.Fatal("fixture did not produce the expected failures")
	}

	// Reject mismatched settings before looking up either provider or changing the series.
	t.Setenv("LLM_BENCH_MAX_TOKENS", "257")
	if got := run(true, false, true); !reflect.DeepEqual(got, first) {
		t.Fatal("incompatible retry replaced the benchmark")
	}
	t.Setenv("LLM_BENCH_MAX_TOKENS", "256")
	t.Setenv("LLM_BENCH_PERF_REF", "121")
	run(true, false, true)
	t.Setenv("LLM_BENCH_PERF_REF", "75")
	fixed := run(true, true, false)
	checkCalls(true)
	if override > 0 && (fixed.Comparable || fixed.Tests[genError].RetryMax != override) {
		t.Fatal("unmarked token override")
	}
	current := repeat(fixed)
	for i := range tasks {
		got := read(current, i)
		if i == genError || i == judgeError {
			if got.ExitCode != 0 || got.Result != "PASS" || got.Response == "" {
				t.Fatalf("%s did not recover: %+v", tasks[i].Name, got)
			}
			if i == judgeError && got.Response != previous[i].Response {
				t.Error("judge retry used a different answer")
			}
		} else if !reflect.DeepEqual(got, previous[i]) {
			t.Errorf("retry changed completed task %s", tasks[i].Name)
		}
		if profile != "" && !reflect.DeepEqual(read(prior, i), previous[i]) {
			t.Errorf("previous attempt modified for %s", tasks[i].Name)
		}
	}
	if profile == "" {
		if v := fixed.Tests[low].Judge; v == nil || v.Score != 2 {
			t.Fatal("lost the valid low score")
		}
		if fixed.Tests[genError].Result != "PASS" || fixed.Tests[judgeError].Result != "PASS" {
			t.Fatal("benchmark still contains missing verdicts")
		}
	} else {
		if current == prior {
			t.Fatal("retry overwrote a completed profile attempt")
		}
		n := runs * len(tasks)
		if e, p, bad := EvaluationCounts(first.ProfileMetrics); e != n-2 || p != n || bad != 2 {
			t.Fatalf("initial coverage %d/%d, %d errors", e, p, bad)
		}
		if e, p, bad := EvaluationCounts(fixed.ProfileMetrics); e != n || p != n || bad != 0 {
			t.Fatalf("retry coverage %d/%d, %d errors", e, p, bad)
		}
		if !reflect.DeepEqual(first.Tests, fixed.Tests) {
			t.Error("retry altered the successful first repeat")
		}
	}
	run(true, true, true)
}

func TestRetrySkipsCompletedValidators(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // Running Docker would fail the test.
	c := Config{Model: endpoint{Name: "openai", Model: "m"}, Judge: endpoint{Name: "openai", Model: "claude"}, Workers: 1, Runs: 1, RetryMissing: true, Root: t.TempDir()}
	if err := makeResultDir(c.dir()); err != nil {
		t.Fatal(err)
	}
	c.Tests = filepath.Join(c.Root, "suite.json")
	if err := writeJSON(c.Tests, []TestCase{{Name: "compiled", Validator: "go", Prompt: "test one"}, {Name: "rejected", Validator: "go", Prompt: "test two"}}); err != nil {
		t.Fatal(err)
	}
	d, err := loadDataset("", c.Tests)
	if err != nil {
		t.Fatal(err)
	}
	b := BenchmarkResult{Model: "m", Backend: "openai", JudgeModel: "claude", Dataset: d.Meta, RunConfig: c.metadata(d)}
	for i, tc := range d.Cases {
		status := []string{"PASS", "FAIL"}[i]
		tr := TestResult{Model: "m", Name: tc.Name, Prompt: tc.Prompt, Validator: tc.Validator, Category: tc.Category, GenerationID: c.generationID(tc), Response: "saved", Compile: status, Result: status}
		if err := saveTest(c.dir(), tr); err != nil {
			t.Fatal(err)
		}
		b.Tests = append(b.Tests, tr)
	}
	if err := writeJSON(filepath.Join(c.dir(), "benchmark.json"), b); err != nil {
		t.Fatal(err)
	}
	other := b.Tests[0]
	other.Response = "an interrupted fresh generation"
	if err := saveTest(c.dir(), other); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), c); err == nil {
		t.Fatal("merged unrelated checkpoint")
	}
	if err := saveTest(c.dir(), b.Tests[0]); err != nil {
		t.Fatal(err)
	}
	c.progress = func(string) { t.Error("accepted task was run again") }
	if got, e := Run(context.Background(), c); e != nil || !reflect.DeepEqual(got.Tests, b.Tests) {
		t.Fatal("finished validations should not run again", e)
	}
}

func TestRetryUsesPaidProfileAnswerAfterCrash(t *testing.T) {
	dir := t.TempDir()
	tc := TestCase{Name: "task", Prompt: "sample", Validator: "none"}
	r := run{c: Config{Profile: Profile, RetryMissing: true}, d: Dataset{Cases: []TestCase{tc}}, stored: make([]TestResult, 1)}
	tr := TestResult{Name: tc.Name, GenerationID: r.c.generationID(tc), ExitCode: 1, Outcome: "INFRA_ERROR"}
	if err := writeJSON(filepath.Join(dir, "task.json"), tr); err != nil {
		t.Fatal(err)
	}
	tr.ExitCode = 0
	tr.Outcome = ""
	tr.Response = "paid checkpoint"
	if err := writeJSON(filepath.Join(dir, "task.answer.json"), tr); err != nil {
		t.Fatal(err)
	}
	if err := r.restoreRepeat(dir, 0); err != nil {
		t.Fatal(err)
	}
	if r.stored[0].ExitCode != 0 || r.stored[0].Response != tr.Response || !missingEvaluation(r.stored[0], true) {
		t.Fatal("new generation ignored")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"data":[]}`) }))
	defer srv.Close()
	r.judge = newClient(endpoint{URL: srv.URL}, Config{})
	// An attempted generator preflight would dereference the nil model client.
	if err := r.checkRetry(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRetryAfterSummaryCommit(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".pending-profile.json")
	r := run{c: Config{RetryMissing: true}, retrySource: filepath.Join(dir, "attempt-A")}
	b, err := r.profileAttempt(dir, marker)
	if err != nil {
		t.Fatal(err)
	}
	r.old.ProfileMetrics = map[string]any{"attempt_dir": filepath.Base(b)}
	r.retrySource = b
	next, err := r.profileAttempt(dir, marker)
	if err != nil || next == b {
		t.Fatal("failed to start a new repair after interrupted cleanup", err)
	}
}

func TestRetryEmptyLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":""},"finish_reason":"length"}],"usage":{"cost":0.002,"completion_tokens":8192}}`)
	}))
	defer srv.Close()
	g, err := newClient(endpoint{URL: srv.URL}, Config{}).generate(context.Background(), "p")
	if err != nil || g.Ok || g.Cost == nil || *g.Cost != 0.002 || g.EvalCount == nil || *g.EvalCount != 8192 {
		t.Fatal("expected chargeable generation failure", err)
	}
}
