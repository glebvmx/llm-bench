package bench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func compareReports(t *testing.T, a, b BenchmarkResult) string {
	t.Helper()
	root := t.TempDir()
	text, err := Compare(reportFile(t, root, "a", a), reportFile(t, root, "b", b))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestCompareScores(t *testing.T) {
	a, b := reportFixture("model-a", 61), reportFixture("model-b", 74)
	b.AverageLatencySec = 4.5
	out := compareReports(t, a, b)
	requireReportText(t, out, "Winner: model-b", "Go pass rate: A=100%  B=100%", "Kubernetes pass rate: A=0%  B=0%", "Terraform pass rate: A=n/a  B=n/a", "Faster (lower latency): A=3.25  B=4.50  → model-a")
	requireReportText(t, compareReports(t, a, a), "Winner: tie")
}

func TestCompareIncompatible(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*BenchmarkResult)
		reason string
	}{
		{"excluded", func(b *BenchmarkResult) { b.Comparable = false }, "comparable=false"},
		{"partial", func(b *BenchmarkResult) { b.ValidatorCoverage["go"] = "partial" }, "incomplete validator coverage"},
		{"no judge", func(b *BenchmarkResult) { b.ScoringMode = "no_judge" }, "missing full"},
		{"missing score", func(b *BenchmarkResult) { b.FinalScore = nil }, "missing full"},
		{"different judge", func(b *BenchmarkResult) { b.JudgeModel = "another" }, "different judge models"},
		{"missing judge", func(b *BenchmarkResult) { b.JudgeModel = "" }, "unknown judge model"},
		{"different judge backend", func(b *BenchmarkResult) { b.RunConfig["judge_backend"] = "another" }, "different judge backends"},
		{"missing judge backend", func(b *BenchmarkResult) { delete(b.RunConfig, "judge_backend") }, "unknown judge backend"},
		{"missing judge configuration", func(b *BenchmarkResult) { delete(b.RunConfig, "judge_config_sha256") }, "missing or invalid judge configuration SHA-256"},
		{"different judge configuration", func(b *BenchmarkResult) { b.RunConfig["judge_config_sha256"] = strings.Repeat("f", 64) }, "different judge configurations"},
		{"missing reference", func(b *BenchmarkResult) { delete(b.RunConfig, "perf_ref") }, "unknown performance reference"},
		{"different reference", func(b *BenchmarkResult) { b.RunConfig["perf_ref"] = 90 }, "different performance references"},
		{"missing dataset", func(b *BenchmarkResult) { b.Dataset = nil }, "missing or invalid dataset"},
		{"different dataset", func(b *BenchmarkResult) { b.Dataset["sha256"] = strings.Repeat("b", 64) }, "different dataset content"},
		{"different test count", func(b *BenchmarkResult) { b.Tests = b.Tests[:1] }, "incomplete test suite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := reportFixture("a", 61), reportFixture("b", 84)
			tc.change(&b)
			b.Notes = []string{"inspect provenance"}
			out := compareReports(t, a, b)
			requireReportText(t, out, "WARNING", tc.reason, "inspect provenance", "Final score")
			if strings.Contains(out, "Winner") || strings.Contains(out, "→") {
				t.Errorf("ranked incompatible runs: %s", out)
			}
			root := t.TempDir()
			reportFile(t, root, "other", b)
			if board := renderLeaderboard(a, root); board != "" {
				t.Errorf("incompatible leaderboard: %s", board)
			}
		})
	}
}

func TestCompareJudgeConfigurationDigest(t *testing.T) {
	a, b := reportFixture("a", 61), reportFixture("b", 84)
	b.RunConfig["judge_config_sha256"] = strings.Repeat("D", 64)
	requireReportText(t, compareReports(t, a, b), "Winner: b")
	// Even identical malformed fields must never qualify two reports for ranking.
	for _, hash := range []any{nil, 42, "", strings.Repeat("d", 63), strings.Repeat("z", 64), " " + strings.Repeat("d", 64)} {
		a.RunConfig["judge_config_sha256"] = hash
		b.RunConfig["judge_config_sha256"] = hash
		out := compareReports(t, a, b)
		requireReportText(t, out, "Final score: A=61.00  B=84.00", "missing or invalid judge configuration SHA-256")
		if strings.Contains(out, "Winner") || strings.Contains(out, "→") {
			t.Errorf("ranked malformed judge configuration %v", hash)
		}
	}
}

func TestCompareLegacyOrMalformed(t *testing.T) {
	root := t.TempDir()
	left := reportFile(t, root, "a", reportFixture("a", 61))
	right := filepath.Join(root, "old.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(right, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"model":"old","tests":[],"final_score":91}`)
	out, err := Compare(left, right)
	if err != nil {
		t.Fatal(err)
	}
	requireReportText(t, out, "old", "91.00", "WARNING")
	if strings.Contains(out, "Winner") {
		t.Fatal("legacy run received a rank")
	}
	for _, s := range []string{`{"model":"mine"}`, `{"tests":null}`, `{"tests":[`, `[]`} {
		write(s)
		if _, err = Compare(left, right); err == nil {
			t.Errorf("accepted invalid report %q", s)
		}
	}
	if _, err = Compare(filepath.Join(root, "missing"), left); err == nil {
		t.Error("missing input ignored")
	}
}

func TestCompareProfiles(t *testing.T) {
	a, b := reportProfileFixture(), reportProfileFixture()
	a.Model, b.Model = "a", "b"
	b.Tests[1].Outcome = "PARTIAL"
	b.ProfileMetrics = ProfileMetrics([][]TestResult{b.Tests})
	out := compareReports(t, a, b)
	requireReportText(t, out, "Profile metrics", "Coverage: A=50.00  B=100.00", "False Refusal Rate: A=50.00  B=0.00", "no final score", "A: a", "B: b", "Evaluated / planned: 2/2")
	if strings.Contains(out, "Winner") {
		t.Error("ranked profile metrics")
	}
	b.RunConfig["judge_config_sha256"] = strings.Repeat("f", 64)
	requireReportText(t, compareReports(t, a, b), "different judge configurations", "Profile metrics")
	delete(b.RunConfig, "judge_config_sha256")
	requireReportText(t, compareReports(t, a, b), "missing or invalid judge configuration SHA-256", "PASS [B]")
	b.Dataset["sha256"] = strings.Repeat("b", 64)
	requireReportText(t, compareReports(t, a, b), "different dataset content")
	out = compareReports(t, a, reportFixture("default", 75))
	requireReportText(t, out, "different run kinds")
	if strings.Contains(out, "False Refusal Rate") || strings.Contains(out, "Winner") {
		t.Error("mixed run kinds")
	}
}

func TestCompareIncompleteSeries(t *testing.T) {
	a, b := reportProfileFixture(), reportProfileFixture()
	b.ProfileMetrics = ProfileMetrics([][]TestResult{b.Tests, {{Name: "a", Outcome: "PASS"}, {Name: "b", Outcome: "INFRA_ERROR"}}})
	delete(b.ProfileMetrics, "evaluation") // historical reports rely on per-test histograms
	b.Comparable = false
	out := compareReports(t, a, b)
	requireReportText(t, out, "PASS [B]: 75.00 ± 25.00%", "Evaluated / planned: 3/4", "WARNING: [B] incomplete evaluation (1 INFRA_ERROR)")
	if strings.Contains(out, "Winner") {
		t.Error("ranked an incomplete series")
	}
}

func TestReportLeaderboard(t *testing.T) {
	root := t.TempDir()
	b := reportFixture("this-model", 75)
	reportFile(t, root, "historic", reportFixture("this-model", 25))
	reportFile(t, root, "other", reportFixture("other-model", 57))
	reportFile(t, root, "best", reportFixture("first-model", 98))
	reportFile(t, root, "excluded", reportProfileFixture())
	uncertain := reportFixture("legacy-model", 99)
	uncertain.Dataset = nil
	reportFile(t, root, "legacy", uncertain)
	old := reportFixture("legacy-judge", 99)
	delete(old.RunConfig, "judge_config_sha256")
	reportFile(t, root, "old", old)
	different := reportFixture("different-judge-settings", 99)
	different.RunConfig["judge_config_sha256"] = strings.Repeat("f", 64)
	reportFile(t, root, "different", different)
	bad := reportFile(t, root, "broken", reportFixture("broken", 99))
	if err := os.WriteFile(bad, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	board := renderLeaderboard(b, root)
	requireReportText(t, board, "Leaderboard", "1. first-model", "2. this-model  final=75.00  <- this run", "3. other-model")
	for _, k := range []string{"25.00", "legacy-model", "legacy-judge", "different-judge-settings", "broken", "profile"} {
		if strings.Contains(board, k) {
			t.Errorf("unexpected %s on board: %s", k, board)
		}
	}
	if renderLeaderboard(old, root) != "" {
		t.Error("ranked current run without judge provenance")
	}
	b.Comparable = false
	if renderLeaderboard(b, root) != "" || renderLeaderboard(reportProfileFixture(), root) != "" {
		t.Error("leaderboard for unranked current run")
	}
}
