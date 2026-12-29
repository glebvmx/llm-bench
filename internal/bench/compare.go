package bench

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func readComparison(path string) (BenchmarkResult, error) {
	var b BenchmarkResult
	data, err := os.ReadFile(path)
	if err != nil {
		return b, err
	}
	if err = json.Unmarshal(data, &b); err != nil {
		return b, fmt.Errorf("%s: invalid benchmark JSON: %w", path, err)
	}
	if b.Tests == nil {
		return b, fmt.Errorf("%s is not a benchmark.json (missing tests)", path)
	}
	if b.Model == "" {
		b.Model = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return b, nil
}

func reportString(obj map[string]any, field string) string {
	s, _ := obj[field].(string)
	return strings.TrimSpace(s)
}

func validReportSHA256(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

// Use the same policy for pairwise comparisons and the directory leaderboard.
// A historical score can still be displayed when a run lacks provenance.
func comparisonWarning(a, b BenchmarkResult) string {
	if a.Profile != b.Profile {
		return "different run kinds"
	}
	hash := reportString(a.Dataset, "sha256")
	otherHash := reportString(b.Dataset, "sha256")
	if hash != "" && otherHash != "" && hash != otherHash {
		return "different dataset content (sha256)"
	}
	if !a.Comparable || !b.Comparable {
		return "one or both runs have comparable=false or an unknown comparability flag"
	}
	if !validReportSHA256(hash) || otherHash == "" {
		return "missing or invalid dataset SHA-256"
	}
	if a.JudgeModel == "" || b.JudgeModel == "" {
		return "unknown judge model"
	}
	if a.JudgeModel != b.JudgeModel {
		return "different judge models"
	}
	backend := reportString(a.RunConfig, "judge_backend")
	if backend == "" || reportString(b.RunConfig, "judge_backend") == "" {
		return "unknown judge backend"
	}
	if backend != reportString(b.RunConfig, "judge_backend") {
		return "different judge backends"
	}
	judgeHash, _ := a.RunConfig["judge_config_sha256"].(string)
	otherJudgeHash, _ := b.RunConfig["judge_config_sha256"].(string)
	if !validReportSHA256(judgeHash) || !validReportSHA256(otherJudgeHash) {
		return "missing or invalid judge configuration SHA-256"
	}
	if !strings.EqualFold(judgeHash, otherJudgeHash) {
		return "different judge configurations"
	}
	if a.Profile != "" {
		return ""
	}
	ref, otherRef := metricNumber(a.RunConfig["perf_ref"]), metricNumber(b.RunConfig["perf_ref"])
	if ref == nil || otherRef == nil || *ref <= 0 || *otherRef <= 0 {
		return "unknown performance reference"
	}
	if *ref != *otherRef {
		return "different performance references"
	}
	for _, run := range []BenchmarkResult{a, b} {
		if run.ScoringMode != "full" || run.FinalScore == nil || len(run.Tests) == 0 {
			return "missing full default-suite score"
		}
		if count := metricNumber(run.Dataset["tests"]); count != nil && *count != float64(len(run.Tests)) {
			return "incomplete test suite"
		}
		for _, coverage := range run.ValidatorCoverage {
			if coverage == "partial" || coverage == "N/A" {
				return "incomplete validator coverage"
			}
		}
	}
	if len(a.Tests) != len(b.Tests) {
		return "different test counts"
	}
	return ""
}

func reportWinner(a, b string, x, y *float64, lower bool) string {
	if x == nil || y == nil {
		return "n/a"
	}
	if *x == *y {
		return "tie"
	}
	if (*x < *y) == lower {
		return a
	}
	return b
}

func reportPassRate(b BenchmarkResult, validator string) *float64 {
	v := b.CompileRate[validator]
	if v.Total <= 0 {
		return nil
	}
	rate := 100 * float64(v.Passed) / float64(v.Total)
	return &rate
}

// Compare displays all available measurements. Only compatible, complete
// default suites are ranked. Profile statistics describe the first repeat
// except for PASS and evaluation counts, which cover the whole series.
func Compare(pathA, pathB string) (string, error) {
	a, err := readComparison(pathA)
	if err != nil {
		return "", err
	}
	b, err := readComparison(pathB)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "======== LLM Bench Compare ========\nA: %s  (%s)\nB: %s  (%s)\n\n", a.Model, pathA, b.Model, pathB)
	warning := comparisonWarning(a, b)
	profiles := a.Profile != "" || b.Profile != ""
	rank := !profiles && warning == ""
	row := func(label string, x, y *float64, format string, lower bool) {
		fmt.Fprintf(&out, "%s: A=%s  B=%s", label, metricString(x, format), metricString(y, format))
		if rank && x != nil && y != nil {
			fmt.Fprintf(&out, "  → %s", reportWinner(a.Model, b.Model, x, y, lower))
		}
		out.WriteByte('\n')
	}
	if !profiles {
		row("Final score", a.FinalScore, b.FinalScore, "%.2f", false)
		if rank {
			fmt.Fprintf(&out, "Winner: %s\n", reportWinner(a.Model, b.Model, a.FinalScore, b.FinalScore, false))
		}
	}
	if warning != "" {
		fmt.Fprintf(&out, "WARNING: %s — not comparable\n", warning)
		for i, r := range []BenchmarkResult{a, b} {
			for _, note := range r.Notes {
				fmt.Fprintf(&out, "  [%c] %s\n", 'A'+i, note)
			}
		}
	}
	out.WriteByte('\n')
	row("Faster (lower latency)", &a.AverageLatencySec, &b.AverageLatencySec, "%.2f", true)
	row("Knowledge", a.KnowledgeScore, b.KnowledgeScore, "%.2f", false)
	row("Validation", a.ValidationScore, b.ValidationScore, "%.2f", false)
	row("Performance", a.PerformanceScore, b.PerformanceScore, "%.2f", false)
	for _, v := range []string{"Kubernetes", "Terraform", "Go"} {
		key := strings.ToLower(v)
		row(v+" pass rate", reportPassRate(a, key), reportPassRate(b, key), "%.0f%%", false)
	}
	if profiles && a.Profile == b.Profile {
		fmt.Fprintf(&out, "\n--- Profile metrics (%s) ---\nProfile runs have no final score.\n", a.Profile)
		for i, m := range []map[string]any{a.ProfileMetrics, b.ProfileMetrics} {
			fmt.Fprintf(&out, "PASS [%c]: %s  Evaluated / planned: %s\n", 'A'+i, profilePassLabel(m), evaluationLabel(m))
			evaluated, planned, infra := EvaluationCounts(m)
			if infra > 0 || evaluated < planned {
				fmt.Fprintf(&out, "WARNING: [%c] incomplete evaluation (%d INFRA_ERROR)\n", 'A'+i, infra)
			}
		}
		out.WriteString("Metrics below describe the first repeat.\n")
		for _, metric := range []struct{ label, block, key, format string }{
			{"Coverage", "coverage", "coverage_rate", "%.2f"},
			{"False Refusal Rate", "refusal", "false_refusal_rate", "%.2f"},
			{"Technical Correctness", "quality", "technical_correctness", "%.2f"},
			{"Analysis Completeness", "quality", "analysis_completeness", "%.2f"},
			{"Hallucination Rate", "quality", "hallucination_rate", "%.2f"},
			{"Cost per test (USD)", "efficiency", "cost_per_test_usd", "%.6f"},
		} {
			left := metricBlock(a.ProfileMetrics, metric.block)
			right := metricBlock(b.ProfileMetrics, metric.block)
			row(metric.label, metricNumber(left[metric.key]), metricNumber(right[metric.key]), metric.format, false)
		}
	}
	return terminalText(out.String()), nil
}

func renderLeaderboard(current BenchmarkResult, root string) string {
	if root == "" || current.Profile != "" || comparisonWarning(current, current) != "" {
		return ""
	}
	dirs, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	type entry struct {
		model string
		score float64
	}
	rows := []entry{{current.Model, *current.FinalScore}}
	seen := map[string]bool{current.Model: true}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		path := filepath.Join(root, dir.Name(), "benchmark.json")
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		r, err := readComparison(path)
		if err != nil || seen[r.Model] || comparisonWarning(current, r) != "" {
			continue
		}
		seen[r.Model] = true
		rows = append(rows, entry{r.Model, *r.FinalScore})
	}
	if len(rows) < 2 {
		return ""
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score == rows[j].score {
			return rows[i].model < rows[j].model
		}
		return rows[i].score > rows[j].score
	})
	var out strings.Builder
	out.WriteString("======== Leaderboard (final score) ========\n")
	rank := 1
	for i, r := range rows {
		if i > 0 && r.score != rows[i-1].score {
			rank = i + 1
		}
		marker := ""
		if r.model == current.Model {
			marker = "  <- this run"
		}
		fmt.Fprintf(&out, "%2d. %s  final=%.2f%s\n", rank, r.model, r.score, marker)
	}
	return out.String()
}
