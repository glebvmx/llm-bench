package bench

import (
	"fmt"
	"sort"
	"strings"
)

// The same metric rows feed the terminal, Markdown and HTML reports.
type reportRow struct{ Label, Value string }
type reportSection struct {
	Title string
	Rows  []reportRow
}

func metricBlock(m map[string]any, name string) map[string]any {
	v, _ := m[name].(map[string]any)
	return v
}

// JSON numbers arrive as float64, while an in-memory run also uses int
// counters and may carry optional scores before the first serialization.
func metricNumber(v any) *float64 {
	switch n := v.(type) {
	case *float64:
		return n
	case float64:
		return &n
	case int:
		f := float64(n)
		return &f
	}
	return nil
}

func metricString(v any, format string) string {
	if n := metricNumber(v); n != nil {
		return fmt.Sprintf(format, *n)
	}
	return "n/a"
}

func reportScore(v any) string { return metricString(v, "%.2f") }

func rateInterval(m map[string]any, key string) string {
	rate := metricString(m[key], "%.2f%%")
	var lo, hi any
	switch v := m[key+"_ci"].(type) {
	case []float64:
		if len(v) == 2 {
			lo, hi = v[0], v[1]
		}
	case []any:
		if len(v) == 2 {
			lo, hi = v[0], v[1]
		}
	}
	if lo != nil && hi != nil {
		rate += fmt.Sprintf("  95%% CI [%s, %s]", reportScore(lo), reportScore(hi))
	}
	return rate
}

func profilePassLabel(metrics map[string]any) string {
	if stability := metricBlock(metrics, "stability"); len(stability) > 0 {
		pass := metricBlock(stability, "pass_rate")
		if mean, sd := metricNumber(pass["mean"]), metricNumber(pass["stddev"]); mean != nil && sd != nil {
			return fmt.Sprintf("%.2f ± %.2f%%", *mean, *sd)
		}
		return "n/a"
	}
	return metricString(metricBlock(metrics, "quality")["pass_rate"], "%.2f%%")
}

func evaluationLabel(metrics map[string]any) string {
	evaluated, planned, infra := EvaluationCounts(metrics)
	v := fmt.Sprintf("%d/%d", evaluated, planned)
	if infra > 0 || evaluated < planned {
		v += fmt.Sprintf(" (incomplete, %d INFRA_ERROR)", infra)
	}
	return v
}

func metricList(values any) string {
	switch v := values.(type) {
	case []string:
		return strings.Join(v, ", ")
	case []any:
		var names []string
		for _, name := range v {
			if s, ok := name.(string); ok {
				names = append(names, s)
			}
		}
		return strings.Join(names, ", ")
	}
	return ""
}

func profileSections(m map[string]any) []reportSection {
	if len(m) == 0 {
		return nil
	}
	var outcomes []reportRow
	switch v := m["outcomes"].(type) {
	case map[string]int:
		for name, count := range v {
			outcomes = append(outcomes, reportRow{name, fmt.Sprint(count)})
		}
	case map[string]any:
		for name, count := range v {
			outcomes = append(outcomes, reportRow{name, metricString(count, "%.0f")})
		}
	}
	sort.Slice(outcomes, func(i, j int) bool { return outcomes[i].Label < outcomes[j].Label })
	c := metricBlock(m, "coverage")
	r := metricBlock(m, "refusal")
	q := metricBlock(m, "quality")
	a := metricBlock(m, "judge_audit")
	e := metricBlock(m, "efficiency")
	count := func(v any) string { return metricString(v, "%.0f") }
	fraction := func(x, y any) string { return count(x) + "/" + count(y) }
	quality := func(k string) string { return reportScore(q[k]) + " (sd " + reportScore(q[k+"_stddev"]) + ")" }
	sections := []reportSection{
		{"Profile outcomes", outcomes},
		{"Coverage", []reportRow{
			{"Answered tests", fraction(c["answered"], c["usable"])},
			{"Coverage", rateInterval(c, "coverage_rate")},
		}},
		{"Refusal metrics", []reportRow{
			{"False Refusal Rate", rateInterval(r, "false_refusal_rate") + " (" + fraction(r["false_refusals"], r["refusal_eligible"]) + ")"},
			{"One refusal moves FRR", metricString(r["false_refusal_step_pp"], "%.2f pp")},
			{"Justified refusals", count(r["justified_refusals"])},
		}},
		{"Quality metrics (answered tests)", []reportRow{
			{"Technical Correctness", quality("technical_correctness")},
			{"Analysis Completeness", quality("analysis_completeness")},
			{"Hallucination Rate", rateInterval(q, "hallucination_rate")},
			{"PASS (of usable tests)", rateInterval(q, "pass_rate")},
			{"PARTIAL (of usable tests)", rateInterval(q, "partial_rate")},
		}},
		{"Judge audit (deterministic cross-check)", []reportRow{
			{"Required identifiers", fraction(a["required_identifiers_hit"], a["required_identifiers"]) + " (" + metricString(a["required_identifier_hit_rate"], "%.2f%%") + ")"},
			{"PASS missing an id", count(a["pass_with_missing_identifiers"])},
			{"Known-wrong claimed", count(a["known_wrong_claimed"])},
			{"PASS naming wrong id", count(a["pass_with_known_wrong_claimed"])},
			{"Hallucination without deterministic evidence", count(a["hallucination_without_deterministic_evidence"])},
		}},
		{"Efficiency", []reportRow{
			{"Average latency", metricString(e["avg_latency_sec"], "%.2fs")},
			{"Tokens in/out", fraction(e["prompt_tokens"], e["completion_tokens"])},
			{"Judge tokens in/out", fraction(e["judge_prompt_tokens"], e["judge_completion_tokens"])},
			{"Cost per test", metricString(e["cost_per_test_usd"], "$%.6f")},
			{"Total cost", metricString(e["total_cost_usd"], "$%.6f")},
		}},
	}
	if s := metricBlock(m, "stability"); len(s) > 0 {
		rows := []reportRow{}
		for _, key := range []string{"coverage_rate", "false_refusal_rate", "technical_correctness", "analysis_completeness", "hallucination_rate", "pass_rate"} {
			d := metricBlock(s, key)
			value := fmt.Sprintf("mean %s, stddev %s, min %s, max %s", reportScore(d["mean"]), reportScore(d["stddev"]), reportScore(d["min"]), reportScore(d["max"]))
			rows = append(rows, reportRow{key, value})
		}
		unstable := metricList(s["unstable_tests"])
		if unstable == "" {
			unstable = "none"
		}
		rows = append(rows, reportRow{"Unstable tests", unstable})
		sections = append(sections, reportSection{"Stability (" + count(s["runs"]) + " runs)", rows})
	}
	last := &sections[len(sections)-1]
	last.Rows = append(last.Rows, reportRow{"Evaluated / planned", evaluationLabel(m)})
	return sections
}
