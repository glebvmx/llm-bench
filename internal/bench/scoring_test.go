package bench

import (
	"reflect"
	"testing"
)

func TestScoreObjectiveFirst(t *testing.T) {
	tps := 30.0
	b := BenchmarkResult{Tests: []TestResult{
		{Name: "go_ok", Validator: "go", Compile: "PASS", DurationSec: 2, TokensPerSec: &tps},
		{Name: "tf_ok", Validator: "terraform", Validate: "PASS", DurationSec: 4, TokensPerSec: &tps},
		{Name: "slo", Validator: "none", Judge: &JudgeVerdict{Score: 9}, DurationSec: 6, TokensPerSec: &tps},
		{Name: "crashloop", Category: "kubernetes", Validator: "none", Judge: &JudgeVerdict{Score: 7}, DurationSec: 1, TokensPerSec: &tps},
	}}
	Score(&b, false, 75)
	if b.ScoringMode != "full" || *b.ValidationScore != 100 || *b.KnowledgeScore != 80 || *b.PerformanceScore != 40 || *b.FinalScore != 80 || b.AverageLatencySec != 3.25 {
		t.Fatalf("unexpected default components: %+v", b)
	}
	b.Tests[0].Judge = &JudgeVerdict{Score: 1}
	Score(&b, false, 30)
	if *b.KnowledgeScore != 80 || *b.PerformanceScore != 100 || *b.FinalScore != 92 {
		t.Errorf("stale artifact verdict changed score: %+v", b)
	}
	Score(&b, true, 30)
	if b.KnowledgeScore != nil || *b.FinalScore != 80 || b.ScoringMode != "no_judge" {
		t.Errorf("reused judge in no-judge mode: %+v", b)
	}
}

func TestScoreCoverage(t *testing.T) {
	b := BenchmarkResult{Tests: []TestResult{
		{Validator: "go", Compile: "PASS", Validate: "FAIL", Judge: &JudgeVerdict{Score: 8}},
		{Validator: "go", Compile: "FAIL", Validate: "PASS", Judge: &JudgeVerdict{Score: 6}},
		{Validator: "kubernetes", Validate: "N/A"},
		{Validator: "terraform", Validate: "N/A"},
		{Validator: "terraform", Validate: "FAIL"},
		{Validator: "none", Judge: &JudgeVerdict{Score: 0}},
	}}
	Score(&b, false, 75)
	wantRates := map[string]CompileRateEntry{"go": {Passed: 1, Total: 2}, "terraform": {Total: 1}}
	wantCoverage := map[string]string{"go": "ok", "terraform": "partial", "kubernetes": "N/A"}
	if !reflect.DeepEqual(b.CompileRate, wantRates) || !reflect.DeepEqual(b.ValidatorCoverage, wantCoverage) {
		t.Errorf("rates=%v coverage=%v", b.CompileRate, b.ValidatorCoverage)
	}
	if *b.ValidationScore != 33.33 || *b.KnowledgeScore != 0 || b.PerformanceScore != nil || *b.FinalScore != 13.33 {
		t.Errorf("N/A exclusion, zero knowledge or missing performance: %+v", b)
	}
}

func TestScoreIncompleteModes(t *testing.T) {
	zero, half, full := 0.0, 50.0, 100.0
	for _, tc := range []struct {
		name                               string
		validation, knowledge, performance *float64
		want                               float64
		mode                               string
	}{
		{"weights", &full, &half, &zero, 60, "full"},
		{"cap without judge", &full, nil, &full, 80, "no_judge"},
		{"cap without validation", nil, &full, &full, 85, "no_validation"},
		{"only validation", &half, nil, nil, 50, "no_judge"},
		{"only performance", nil, nil, &half, 50, "no_judge"},
		{"only knowledge", nil, &full, nil, 50, "no_validation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, mode := finalScore(tc.validation, tc.knowledge, tc.performance)
			if got == nil || *got != tc.want || mode != tc.mode {
				t.Errorf("got score=%v mode=%q", got, mode)
			}
		})
	}
	b := BenchmarkResult{}
	Score(&b, false, 0)
	if b.FinalScore != nil || b.AverageLatencySec != 0 || b.ScoringMode != "incomplete" {
		t.Errorf("empty suite: %+v", b)
	}
}

func TestScoreThroughputAndLatencyFallback(t *testing.T) {
	b := BenchmarkResult{Tests: []TestResult{{DurationSec: 40}, {DurationSec: 20}, {DurationSec: 0}}}
	Score(&b, false, 0)
	if b.AverageLatencySec != 20 || *b.PerformanceScore != 50 {
		t.Errorf("latency fallback should ignore non-positive durations: %+v", b)
	}
	tps := 30.0
	b.Tests[0].TokensPerSec = &tps
	Score(&b, false, 0)
	if *b.PerformanceScore != 40 {
		t.Errorf("throughput fallback reference: %+v", b)
	}
}
