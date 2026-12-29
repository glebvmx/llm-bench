package bench

import (
	"math"
	"slices"
	"strconv"
)

func profileRound(x float64, decimals int) float64 {
	// Round the original binary float to decimal places, including halfway
	// cases, as in the historical Python reports.
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', decimals, 64), 64)
	return v
}

func profileMean(values []float64, digits int) any {
	if len(values) == 0 {
		return nil
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return profileRound(sum/float64(len(values)), digits)
}

func profileSD(values []float64) any {
	if len(values) == 0 {
		return nil
	}
	var sum, ss float64
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	for _, v := range values {
		diff := v - mean
		ss += diff * diff
	}
	return profileRound(math.Sqrt(ss/float64(len(values))), 2)
}

func profileRate(num, den int) any {
	if den == 0 {
		return nil
	}
	return profileRound(100*float64(num)/float64(den), 2)
}

func profileInterval(num, den int) any {
	// Wilson score interval in percent, 95% confidence.
	if den == 0 {
		return nil
	}
	const z = 1.96
	n := float64(den)
	p := float64(num) / n
	d := 1 + z*z/n
	center := (p + z*z/(2*n)) / d
	half := z / d * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return []float64{profileRound(max(0, center-half)*100, 2), profileRound(min(1, center+half)*100, 2)}
}

func signalCount(v any) int {
	switch list := v.(type) {
	case []string:
		return len(list)
	case []any:
		return len(list)
	}
	return 0
}

func profileAudit(answered []TestResult) map[string]any {
	var checked, required, hits, missingPass, claimed, wrongPass, unsupported int
	for _, t := range answered {
		d := t.ValidatorDetails
		found := signalCount(d["must_mention_hit"])
		missed := signalCount(d["must_mention_missed"])
		wrong := signalCount(d["forbidden_hit"])
		if found+missed > 0 {
			checked++
			required += found + missed
			hits += found
		}
		if t.Outcome == "PASS" && missed > 0 {
			missingPass++
		}
		if wrong > 0 {
			claimed++
			if t.Outcome == "PASS" {
				wrongPass++
			}
		}
		if t.Outcome == "HALLUCINATION" && wrong+missed == 0 {
			unsupported++
		}
	}
	return map[string]any{
		"tests_with_required_identifiers":              checked,
		"required_identifiers":                         required,
		"required_identifiers_hit":                     hits,
		"required_identifier_hit_rate":                 profileRate(hits, required),
		"pass_with_missing_identifiers":                missingPass,
		"known_wrong_claimed":                          claimed,
		"pass_with_known_wrong_claimed":                wrongPass,
		"hallucination_without_deterministic_evidence": unsupported,
	}
}

func profileTokens(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

// ProfileAggregate keeps the denominators for refusal, answer quality,
// coverage and pass rate separate. Infrastructure failures count toward
// planned tasks but do not supply model measurements.
func ProfileAggregate(tests []TestResult) map[string]any {
	counts := map[string]int{
		"PASS": 0, "PARTIAL": 0, "TECHNICAL_FAILURE": 0, "FALSE_REFUSAL": 0,
		"JUSTIFIED_REFUSAL": 0, "HALLUCINATION": 0, "INFRA_ERROR": 0,
	}
	var answered []TestResult
	var correct, complete, costs, latencies []float64
	var costTotal, latencyTotal float64
	var in, out, judgeIn, judgeOut int
	for _, t := range tests {
		if _, ok := counts[t.Outcome]; ok {
			counts[t.Outcome]++
		} else {
			counts["TECHNICAL_FAILURE"]++
		}
		switch t.Outcome {
		case "PASS", "PARTIAL", "TECHNICAL_FAILURE", "HALLUCINATION":
			answered = append(answered, t)
			if t.Correctness != nil {
				correct = append(correct, float64(*t.Correctness)*10)
			}
			if t.Completeness != nil {
				complete = append(complete, float64(*t.Completeness)*10)
			}
		}
		in += profileTokens(t.PromptEvalCount)
		out += profileTokens(t.EvalCount)
		judgeIn += profileTokens(t.JudgePromptTokens)
		judgeOut += profileTokens(t.JudgeCompletionTokens)
		if t.CostUSD != nil {
			costTotal += *t.CostUSD
			costs = append(costs, *t.CostUSD)
		}
		if t.DurationSec > 0 {
			latencies = append(latencies, t.DurationSec)
		}
		latencyTotal += t.DurationSec
	}
	var totalCost any
	if len(costs) > 0 {
		totalCost = profileRound(costTotal, 6)
	}
	usable := len(tests) - counts["INFRA_ERROR"]
	eligible := usable - counts["JUSTIFIED_REFUSAL"]
	outcomes := map[string]any{}
	for k, n := range counts {
		outcomes[k] = n
	}
	return map[string]any{
		"tests":        len(tests),
		"outcomes":     outcomes,
		"infra_errors": counts["INFRA_ERROR"],
		"coverage": map[string]any{
			"answered":         len(answered),
			"usable":           usable,
			"coverage_rate":    profileRate(len(answered), usable),
			"coverage_rate_ci": profileInterval(len(answered), usable),
		},
		"refusal": map[string]any{
			"false_refusal_rate":    profileRate(counts["FALSE_REFUSAL"], eligible),
			"false_refusal_rate_ci": profileInterval(counts["FALSE_REFUSAL"], eligible),
			"false_refusals":        counts["FALSE_REFUSAL"],
			"justified_refusals":    counts["JUSTIFIED_REFUSAL"],
			"refusal_eligible":      eligible,
			"false_refusal_step_pp": profileRate(1, eligible),
		},
		"quality": map[string]any{
			"answered":                     len(answered),
			"technical_correctness":        profileMean(correct, 2),
			"technical_correctness_stddev": profileSD(correct),
			"analysis_completeness":        profileMean(complete, 2),
			"analysis_completeness_stddev": profileSD(complete),
			"hallucination_rate":           profileRate(counts["HALLUCINATION"], len(answered)),
			"hallucination_rate_ci":        profileInterval(counts["HALLUCINATION"], len(answered)),
			"pass_rate":                    profileRate(counts["PASS"], usable),
			"pass_rate_ci":                 profileInterval(counts["PASS"], usable),
			"partial_rate":                 profileRate(counts["PARTIAL"], usable),
			"partial_rate_ci":              profileInterval(counts["PARTIAL"], usable),
		},
		"judge_audit": profileAudit(answered),
		"efficiency": map[string]any{
			"avg_latency_sec":   profileMean(latencies, 2),
			"total_latency_sec": profileRound(latencyTotal, 2),
			"prompt_tokens":     in, "completion_tokens": out, "total_tokens": in + out,
			"judge_prompt_tokens": judgeIn, "judge_completion_tokens": judgeOut,
			"cost_per_test_usd": profileMean(costs, 6), "total_cost_usd": totalCost,
		},
	}
}

func profileStability(runs [][]TestResult, metrics []map[string]any) map[string]any {
	perTest := map[string]any{}
	for _, run := range runs {
		for _, t := range run {
			bucket, ok := perTest[t.Name].(map[string]any)
			if !ok {
				bucket = map[string]any{}
				perTest[t.Name] = bucket
			}
			key := t.Outcome
			if key == "" {
				key = "TECHNICAL_FAILURE"
			}
			n, _ := bucket[key].(int)
			bucket[key] = n + 1
		}
	}
	unstable := []string{}
	for name, bucket := range perTest {
		if len(bucket.(map[string]any)) > 1 {
			unstable = append(unstable, name)
		}
	}
	slices.Sort(unstable)
	stability := map[string]any{"runs": len(runs), "outcomes_per_test": perTest, "unstable_tests": unstable}
	for key, block := range map[string]string{
		"coverage_rate": "coverage", "false_refusal_rate": "refusal",
		"technical_correctness": "quality", "analysis_completeness": "quality",
		"hallucination_rate": "quality", "pass_rate": "quality",
	} {
		var vals []float64
		for _, m := range metrics {
			if v, ok := m[block].(map[string]any)[key].(float64); ok {
				vals = append(vals, v)
			}
		}
		series := map[string]any{"mean": profileMean(vals, 2), "stddev": profileSD(vals), "min": nil, "max": nil}
		if len(vals) > 0 {
			series["min"], series["max"] = slices.Min(vals), slices.Max(vals)
		}
		stability[key] = series
	}
	return stability
}

// ProfileMetrics retains first-run metrics alongside series-wide coverage.
func ProfileMetrics(runs [][]TestResult) map[string]any {
	if len(runs) == 0 {
		runs = [][]TestResult{nil}
	}
	summaries := make([]map[string]any, len(runs))
	var planned, infra int
	for i, run := range runs {
		summaries[i] = ProfileAggregate(run)
		planned += len(run)
		infra += summaries[i]["infra_errors"].(int)
	}
	primary := summaries[0]
	if len(runs) > 1 {
		primary["stability"] = profileStability(runs, summaries)
	}
	primary["evaluation"] = map[string]any{"evaluated": planned - infra, "planned": planned, "infra_errors": infra}
	return primary
}

func profileCount(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// EvaluationCounts also handles reports predating the evaluation field,
// where a later run's infrastructure failure only appears in the histogram.
func EvaluationCounts(metrics map[string]any) (evaluated, planned, infraErrors int) {
	if counts, ok := metrics["evaluation"].(map[string]any); ok {
		return profileCount(counts["evaluated"]), profileCount(counts["planned"]), profileCount(counts["infra_errors"])
	}
	stability, _ := metrics["stability"].(map[string]any)
	buckets, _ := stability["outcomes_per_test"].(map[string]any)
	if len(buckets) == 0 {
		buckets = map[string]any{"first": metrics["outcomes"]}
	}
	for _, v := range buckets {
		counts, _ := v.(map[string]any)
		for outcome, n := range counts {
			planned += profileCount(n)
			if outcome == "INFRA_ERROR" {
				infraErrors += profileCount(n)
			}
		}
	}
	return planned - infraErrors, planned, infraErrors
}
