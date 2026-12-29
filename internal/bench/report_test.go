package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reportFixture(model string, score float64) BenchmarkResult {
	speed := 30.0
	b := BenchmarkResult{
		Model: model, BenchmarkVersion: "0.1.0", Date: "2026-12-01", Backend: "openrouter",
		Tests: []TestResult{
			{Name: "go_ok", Category: "go", Validator: "go", Prompt: "Write me a program", Response: "```go\npackage main\n```", DurationSec: 2, TokensPerSec: &speed, Result: "PASS", Compile: "PASS", ValidationLog: "=== go build ===\n" + strings.Repeat("x", 500)},
			{Name: "crashloop", Category: "kubernetes", Validator: "kubernetes", Prompt: "Use a Deployment", Response: "kind: Deployment", DurationSec: 1, Result: "FAIL", Validate: "FAIL", Warnings: []string{"schema mismatch in container ports", "schema mismatch in container ports"}},
			{Name: "slo", Category: "sre", Validator: "none", Prompt: "p", Response: "r", DurationSec: 6, Judge: &JudgeVerdict{Score: 9, Reason: "correct"}, JudgeModel: "judge", Result: "PASS"},
			{Name: "probe", Category: "devops", Validator: "none", Prompt: "p", Response: "r", DurationSec: 4, Judge: &JudgeVerdict{Score: 3, Reason: "incorrect", Issues: []string{"wrong endpoint"}}, JudgeModel: "judge", Result: "FAIL"},
		},
		Comparable: true, JudgeModel: "judge",
		Dataset: map[string]any{"sha256": strings.Repeat("a", 64), "tests": 4},
		RunConfig: map[string]any{
			"judge_backend": "teamorouter", "judge_config_sha256": strings.Repeat("d", 64), "perf_ref": 75,
			"generation_cost_usd": 0.004, "generation_cost_kind": "reported",
			"judge_cost_usd": 0.075, "judge_cost_kind": "estimated",
		},
	}
	Score(&b, false, 75)
	b.FinalScore = &score
	return b
}

func requireReportText(t *testing.T, got string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(got, fragment) {
			t.Errorf("missing %q in report", fragment)
		}
	}
}

func reportFile(t *testing.T, root, name string, b BenchmarkResult) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "benchmark.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReportPerformance(t *testing.T) {
	b := reportFixture("a", 61)
	b.Tests = append(b.Tests, TestResult{Name: "zero"})
	r := newReport(b)
	rows := fmt.Sprint(r.Performance)
	requireReportText(t, rows, "3.25s", "slo (6.00s)", "crashloop (1.00s)", "30.00")
	b.Tests = nil
	r = newReport(b)
	if len(r.Performance) != 0 || r.Throughput != "n/a" {
		t.Fatal(r.Performance, r.Throughput)
	}
}

func TestReportDetailed(t *testing.T) {
	b := reportFixture("a", 61)
	md := RenderMarkdown(b)
	page, err := RenderHTML(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{md, page} {
		requireReportText(t, text, "Judge configuration SHA-256", strings.Repeat("d", 64))
		requireReportText(t, text, "Validation", "Knowledge", "Performance", "go_ok", "Prompt", "Full model response", "Extracted code blocks", "wrong endpoint", strings.Repeat("x", 500), "9/10", "$0.004000 (reported)", "$0.075000 (estimated)")
	}
	requireReportText(t, md, "## Validation (objective tools)", "## Knowledge (judge, text tasks only)", "## Performance", "### `go_ok`", "**Knowledge:** N/A", "**Knowledge:** 9/10", "Knowledge score", "Failed tests", "Comparable", "Full validation output")
	requireReportText(t, page, "<!DOCTYPE html>", "badge", "Avg tok/s", "id=\"test-0\"", "href=\"#test-0\"", "Validation log")
	if strings.Contains(page, "ZgotmplZ") {
		t.Fatal("unsafe template value")
	}
}

func TestReportConsole(t *testing.T) {
	b := reportFixture("a", 61)
	out := RenderConsole(b, t.TempDir())
	requireReportText(t, out, "go_ok", "crashloop", "Failed:", "judge=3", "Warnings:", "schema mismatch", "3.25s", "30.00", "$0.075000 (estimated)")
	if strings.Count(out, "schema mismatch") != 1 {
		t.Errorf("duplicate warnings: %s", out)
	}
	if strings.Contains(out, "Leaderboard") {
		t.Error("ranked a single run")
	}
}

func TestReportUntrustedContent(t *testing.T) {
	b := reportFixture("unsafe", 70)
	attack := "</code><script>alert(1)</script>"
	b.Tests[0].Name = "odd|name"
	b.Tests[0].Response = "````\n" + attack + "\n````"
	b.Tests[0].Prompt = attack
	b.Tests[0].ValidationLog = attack
	b.Tests[2].Judge.Reason = attack
	b.Notes = []string{attack, "\x1b[0m"}
	b.RunConfig["api_key"] = "not-for-display"
	md := RenderMarkdown(b)
	page, err := RenderHTML(b)
	if err != nil {
		t.Fatal(err)
	}
	requireReportText(t, page, "&lt;script&gt;alert(1)&lt;/script&gt;")
	requireReportText(t, md, "`````\n"+b.Tests[0].Response+"\n`````", "odd\\|name", "&lt;script&gt;")
	if strings.Contains(page, "<script>") {
		t.Error("active model HTML")
	}
	out := RenderConsole(b, "")
	if strings.Contains(out, "\x1b") {
		t.Error("ANSI escape in console output")
	}
	if strings.Contains(page+md+out, "not-for-display") {
		t.Error("dumped private config field")
	}
}

func reportProfileFixture() BenchmarkResult {
	b := reportFixture("profile", 61)
	b.Profile = "defensive-security"
	b.ScoringMode = "profile"
	b.FinalScore = nil
	points := 9
	b.Tests = []TestResult{{Name: "a", Outcome: "PASS", Correctness: &points, Completeness: &points}, {Name: "b", Outcome: "FALSE_REFUSAL"}}
	b.ProfileMetrics = ProfileMetrics([][]TestResult{b.Tests})
	return b
}

func TestReportProfileSections(t *testing.T) {
	b := reportProfileFixture()
	second := []TestResult{{Name: "a", Outcome: "PASS"}, {Name: "b", Outcome: "INFRA_ERROR"}}
	b.ProfileMetrics = ProfileMetrics([][]TestResult{b.Tests, second})
	metricBlock(b.ProfileMetrics, "stability")["unstable_tests"] = []string{"<script>bad</script>"}
	b.Comparable = false
	outputs := func(b BenchmarkResult) []string {
		t.Helper()
		page, err := RenderHTML(b)
		if err != nil {
			t.Fatal(err)
		}
		return []string{page, RenderMarkdown(b), RenderConsole(b, t.TempDir())}
	}
	all := outputs(b)
	requireReportText(t, all[0], "&lt;script&gt;bad&lt;/script&gt;")
	if strings.Contains(all[0], "<script>") {
		t.Fatal("active HTML in unstable test names")
	}
	requireReportText(t, all[1], "## Profile metrics")
	for _, text := range all {
		requireReportText(t, text, "Profile outcomes", "Coverage", "95% CI", "Refusal metrics", "False Refusal Rate", "One refusal moves FRR", "Quality metrics", "Stability (2 runs)", "Judge audit", "3/4 (incomplete, 1 INFRA_ERROR)", "PASS", "FALSE_REFUSAL")
	}
	// JSON round trips change numeric and slice types. Every section must
	// still show the same measurements when reading historical results.
	restored, err := readComparison(reportFile(t, t.TempDir(), "historical", b))
	if err != nil {
		t.Fatal(err)
	}
	for i, text := range outputs(restored) {
		if text != all[i] {
			t.Errorf("format %d changed on round trip", i)
		}
	}
	if len(profileSections(nil)) != 0 {
		t.Error("unwanted profile sections")
	}
}

func TestReportFullProfile(t *testing.T) {
	b := reportProfileFixture()
	b.Tests = nil
	for i := 1; i <= 14; i++ {
		b.Tests = append(b.Tests, TestResult{Name: fmt.Sprintf("case_%02d", i), Outcome: "PASS", Response: fmt.Sprintf("answer_%02d", i)})
	}
	b.ProfileMetrics = ProfileMetrics([][]TestResult{b.Tests})
	page, err := RenderHTML(b)
	if err != nil {
		t.Fatal(err)
	}
	requireReportText(t, page, "14/14", "$0.075000 (estimated)", "case_14", "answer_14", "100.00%")
	if strings.Count(page, "class=\"panel test\"") != 14 {
		t.Error("missing per-test sections")
	}
}
