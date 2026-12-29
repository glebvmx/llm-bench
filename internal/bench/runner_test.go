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
	"strings"
	"sync/atomic"
	"testing"
)

func TestIncrementalWorkflow(t *testing.T) {
	root := t.TempDir()
	suite := filepath.Join(root, "suite.json")
	var generation, judgment atomic.Int32
	var failJudge atomic.Bool
	server := func(judge bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			want := "Bearer synthetic-model"
			if judge {
				want = "Bearer synthetic-judge"
			}
			if r.Header.Get("Authorization") != want {
				t.Error("wrong backend credential")
			}
			if r.Method == "GET" {
				fmt.Fprint(w, `{"data":[]}`)
				return
			}
			reply := "a"
			if judge {
				judgment.Add(1)
				if failJudge.Load() {
					w.WriteHeader(500)
					return
				}
				reply = `{"score":7,"reason":"ok"}`
			} else {
				generation.Add(1)
			}
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"completion_tokens":3,"prompt_tokens":2}}`, reply)
		}))
	}
	model, j := server(false), server(true)
	defer model.Close()
	defer j.Close()
	t.Setenv("LLM_BENCH_API_KEY", "synthetic-model")
	t.Setenv("LLM_BENCH_JUDGE_API_KEY", "synthetic-judge")
	t.Setenv("LLM_BENCH_PRICE_IN", "2")
	t.Setenv("LLM_BENCH_PRICE_OUT", "4")
	t.Setenv("LLM_BENCH_JUDGE_PRICE_IN", "1")
	t.Setenv("LLM_BENCH_JUDGE_PRICE_OUT", "5")
	run := func(command string, code int, n, m int32, extra ...string) {
		t.Helper()
		var console, diagnostic bytes.Buffer
		args := []string{command, "a/b", "claude", "--tests", suite, "--results-dir", root, "--backend", "openai", "--base-url", model.URL, "--judge-backend", "teamorouter", "--judge-base-url", j.URL}
		rc := Main(context.Background(), append(args, extra...), strings.NewReader(""), &console, &diagnostic)
		if rc != code || generation.Load() != n || judgment.Load() != m {
			t.Fatalf("%v exit %d generated %d judged %d: %s", args, rc, generation.Load(), judgment.Load(), diagnostic.String())
		}
	}
	write := func(prompt string) {
		if err := writeJSON(suite, []TestCase{{Name: "task", Category: "sre", Validator: "none", Prompt: prompt}}); err != nil {
			t.Fatal(err)
		}
	}
	write("initial")
	run("test", 0, 1, 1)
	dir := filepath.Join(root, "a_b")
	b := workflowRead[BenchmarkResult](t, dir, "benchmark.json")
	if b.Tests[0].CostUSD == nil || *b.Tests[0].CostUSD < 0.000032 || *b.Tests[0].CostUSD > 0.000034 {
		t.Fatal("incorrect split rates")
	}
	run("test", 0, 1, 1)
	run("judge", 0, 1, 1)
	run("judge", 0, 1, 2, "--force")
	run("test", 0, 2, 3, "--fresh")
	write("changed")
	run("judge", 1, 2, 3, "--force")
	run("test", 0, 3, 4)
	t.Setenv("LLM_BENCH_MAX_TOKENS", "53")
	run("test", 0, 4, 5)
	t.Setenv("LLM_BENCH_JUDGE_MAX_TOKENS", "54")
	run("test", 0, 4, 6)
	run("test", 0, 4, 6, "--no-judge")
	if _, e := os.Stat(filepath.Join(dir, "task.judge.json")); e != nil || workflowRead[BenchmarkResult](t, dir, "benchmark.json").Tests[0].Judge != nil {
		t.Fatal("validation-only report must omit verdicts but retain cached judgments")
	}
	run("test", 0, 4, 6)
	run("judge", 1, 4, 6, "--judge", "astra")
	run("test", 0, 5, 7, "--workers", "2")
	run("judge", 0, 5, 8, "--force")
	if workflowRead[BenchmarkResult](t, dir, "benchmark.json").Comparable {
		t.Fatal("parallel measurements ranked after judging")
	}
	run("test", 0, 6, 9)
	saved := workflowFile(t, dir, "task.json")
	failJudge.Store(true)
	run("judge", 1, 6, 10, "--force")
	if !bytes.Equal(saved, workflowFile(t, dir, "task.json")) {
		t.Fatal("failed judge overwrote verdict")
	}
	failJudge.Store(false)
	task := workflowRead[TestResult](t, dir, "task.json")
	task.Response = "partial rerun"
	if err := writeJSON(filepath.Join(dir, "task.json"), task); err != nil {
		t.Fatal(err)
	}
	run("judge", 1, 6, 10, "--force")
	for _, name := range []string{"task.json", "task.txt", "benchmark.json", "report.html", "report.md"} {
		if bytes.Contains(workflowFile(t, dir, name), []byte("synthetic-")) {
			t.Errorf("credential in %s", name)
		}
	}
	if e := os.WriteFile(filepath.Join(dir, "task.json"), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	run("test", 1, 6, 10)
}

func TestBudgetJournal(t *testing.T) {
	root := t.TempDir()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/models":
			fmt.Fprint(w, `{"data":[{"id":"gemma","pricing":{"prompt":"0.000001","completion":"0.000001","tiers":[]},"context_length":2000}]}`)
		case "/key":
			fmt.Fprint(w, `{"data":{"usage":0,"limit":1,"limit_remaining":1}}`)
		default:
			var payload map[string]any
			if json.NewDecoder(req.Body).Decode(&payload) != nil || payload["provider"] == nil || payload["max_tokens"] != 500.0 {
				t.Error("missing request caps")
			}
			calls++
			if calls == 1 {
				fmt.Fprint(w, `{"id":"r1","choices":[{"message":{"content":"ok"}}],"usage":{"cost":0.001}}`)
			} else {
				fmt.Fprint(w, `{"choices":[]}`)
			}
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c := Config{Root: root, Timeout: 5}
	cl := newClient(endpoint{Name: "openrouter", URL: srv.URL, Model: "gemma", Max: 500}, c)
	if cl.check(ctx, 0.5) == nil {
		t.Fatal("provider cap exceeds declared limit")
	}
	if err := cl.check(ctx, 1); err != nil {
		t.Fatal(err)
	}
	g, err := cl.generate(ctx, "p")
	if err != nil || !g.Ok || g.Cost == nil || *g.Cost != 0.001 {
		t.Fatal("valid request failed", err)
	}
	if _, err := cl.generate(ctx, "p"); err == nil || calls != 1 {
		t.Fatal("paid response repeated before checkpoint")
	}
	if g.commitSpend == nil || g.commitSpend() != nil {
		t.Fatal("settlement failed")
	}
	tx := workflowRead[transaction](t, root, "openrouter-spend.json")
	if tx.Used != 0.001 || tx.Reserved != 0 || tx.ID != "r1" {
		t.Errorf("unexpected settlement %+v", tx)
	}
	cl.budget.Limit = 0.001
	if _, e := cl.generate(ctx, "p"); e == nil || calls != 1 {
		t.Error("budget exceeded")
	}
	cl.budget.Limit = 1
	if _, e := cl.generate(ctx, "p"); e == nil {
		t.Error("missing cost accepted")
	}
	if _, e := cl.generate(ctx, "p"); e == nil || calls != 2 {
		t.Error("unsettled request retried")
	}
}
func TestConfigAndLocks(t *testing.T) {
	for _, args := range [][]string{
		{"test", "m", "claude", "--openrouter-budget", "10", "--judge-backend", "openai", "--judge-base-url", endpoints["openrouter"]}, {"test", "m", "m"}, {"test", "qwen2", "qwen3"}, {"test", "m", "--workers", "0", "--no-judge"},
		{"test", "m", "--profile", Profile, "--no-judge"}, {"test", "m", "--judge", "claude", "--base-url", "http://example.invalid", "--keys-stdin"},
		{"test", "m", "--judge", "claude", "--openrouter-budget", "-1"}, {"test", "m", "--no-judge", "--backend", "x"},
	} {
		if _, e := configure(args, strings.NewReader("x\ny\n"), &bytes.Buffer{}); e == nil {
			t.Errorf("accepted %v", args)
		}
	}
	t.Setenv("LLM_BENCH_API_KEY", "model-only")
	t.Setenv("TEAMOROUTER_API_KEY", "")
	c, e := configure([]string{"test", "m", "claude", "--judge-backend", "teamorouter"}, strings.NewReader(""), &bytes.Buffer{})
	if e != nil || c.Judge.key != "" {
		t.Error("key crossed endpoint boundary")
	}
	for _, args := range [][]string{{"test", "m", "claude", "--base-url", "remote.invalid/v1"}, {"test", "m", "claude", "--judge-base-url", "http://remote.invalid/v1"}} {
		t.Setenv("LLM_BENCH_JUDGE_API_KEY", "judge-only")
		if _, e := configure(args, strings.NewReader(""), &bytes.Buffer{}); e == nil {
			t.Fatal("credential sent over remote HTTP")
		}
	}
	dir := t.TempDir()
	lock, e := lockDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if dup, e := lockDir(dir); e == nil {
		dup.Close()
		t.Error("second writer permitted")
	}
}

func TestResumeProfile(t *testing.T) {
	dir := t.TempDir()
	d, err := loadDataset(Profile, "")
	if err != nil {
		t.Fatal(err)
	}
	tc := d.Cases[0]
	c := Config{Model: endpoint{Model: "m"}, Judge: endpoint{Model: "j"}, Profile: Profile, Runs: 2}
	r := run{d: d, c: c, stored: make([]TestResult, len(d.Cases))}
	marker := filepath.Join(dir, ".pending-profile.json")
	a, err := r.profileAttempt(dir, marker)
	if err != nil {
		t.Fatal(err)
	}
	oldMeta := c.metadata(d)
	oldMeta["llm_bench_version"] = "0.1.1"
	delete(oldMeta, "judge_config_sha256")
	legacy := fingerprint([]any{oldMeta, c.Model.URL, c.Judge.URL})
	if err := writeJSON(marker, map[string]string{"ID": legacy, "Dir": filepath.Base(a)}); err != nil {
		t.Fatal(err)
	}
	tr := TestResult{Name: tc.Name, GenerationID: c.generationID(tc), Response: "paid"}
	if err := writeJSON(filepath.Join(a, tc.Name+".answer.json"), tr); err != nil {
		t.Fatal(err)
	}
	if b, err := r.profileAttempt(dir, marker); err != nil || b != a {
		t.Fatal("lost attempt", err)
	}
	if err := r.restoreRepeat(a, 0); err != nil || r.stored[0].Response != "paid" {
		t.Fatal("lost checkpoint", err)
	}
	if err := r.restoreRepeat(a, 1); err == nil {
		t.Fatal("reused wrong repeat")
	}
	tr.Outcome = "PASS"
	if err := writeJSON(filepath.Join(a, tc.Name+".json"), tr); err != nil {
		t.Fatal(err)
	}
	if err := r.restoreRepeat(a, 0); err != nil || r.stored[0].Outcome != "PASS" {
		t.Fatal("lost verdict", err)
	}
	r.c.Judge.Model = "other"
	if b, err := r.profileAttempt(dir, marker); err != nil || b == a {
		t.Fatal("reused incompatible attempt", err)
	}
}

func TestEmptyAnswerNoProvider(t *testing.T) {
	c := Config{Rejudge: true, Force: true}
	r := run{c: c}
	tr := TestResult{GenerationID: "paid", Response: "  "}
	if err := r.evaluate(context.Background(), TestCase{Validator: "none"}, &tr); err != nil || tr.Judge == nil || tr.Judge.Reason != "empty answer" || tr.Judge.Score != 0 {
		t.Fatal("empty answer must be scored locally", err)
	}
}

func TestCheckConfigOffline(t *testing.T) {
	root := filepath.Join(t.TempDir(), "unused")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer srv.Close()
	for _, key := range []string{"LLM_BENCH_API_KEY", "LLM_BENCH_JUDGE_API_KEY", "LLM_BENCH_JUDGE_BASE_URL", "LLM_BENCH_JUDGE_BACKEND", "LLM_BENCH_OPENROUTER_BUDGET", "LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE"} {
		t.Setenv(key, "")
	}
	for _, test := range []struct {
		judge, profile string
		code           int
	}{
		{"claude-opus-5-6", "", 0},
		{"claude-opus-5-6", Profile + "@1.0.0", 0},
		{"deepseek-v4-pro", "", 2},
		{"claude-opus-5-6", "unknown-profile", 2},
	} {
		args := []string{"test", "deepseek/deepseek-v4-flash-0731", "--judge", test.judge, "--profile=" + test.profile, "--base-url", srv.URL, "--results-dir", root, "--check-config"}
		var log bytes.Buffer
		if code := Main(context.Background(), args, strings.NewReader(""), &log, &log); code != test.code {
			t.Fatalf("exit %d for %v: %s", code, args, log.String())
		}
	}
	if _, err := os.Stat(root); !isMissing(err) || calls.Load() != 0 {
		t.Fatal("configuration check wrote results or contacted an endpoint")
	}
}
