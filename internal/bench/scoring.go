package bench

import "math"

// Match the original suite's 2-place rounding, including its epsilon.
// Profile statistics have their own rounding rules.
func roundedScore(value float64) *float64 {
	n := math.RoundToEven((value+1e-12)*100) / 100
	return &n
}

// Score computes default-suite components. Eligibility for comparison is
// determined by the runner, which also knows the judge and cache provenance.
func Score(b *BenchmarkResult, noJudge bool, perfRef float64) {
	b.ValidationScore, b.KnowledgeScore, b.PerformanceScore = nil, nil, nil
	b.CompileRate = map[string]CompileRateEntry{}
	b.ValidatorCoverage = map[string]string{}
	planned := map[string]int{}
	var passed, validated, judged, points, rateCount, latencyCount int
	var rates, positiveLatency, totalLatency float64
	for _, t := range b.Tests {
		totalLatency += t.DurationSec
		if t.DurationSec > 0 {
			positiveLatency += t.DurationSec
			latencyCount++
		}
		if t.TokensPerSec != nil && *t.TokensPerSec > 0 {
			rates += *t.TokensPerSec
			rateCount++
		}
		var status string
		switch t.Validator {
		case "none", "":
			// Ignore stale judge verdicts on objective tasks in historical results.
			if !noJudge && t.Judge != nil {
				points += t.Judge.Score
				judged++
			}
			continue
		case "go":
			status = t.Compile
		case "terraform", "kubernetes":
			status = t.Validate
		default:
			continue
		}
		planned[t.Validator]++
		if status != "PASS" && status != "FAIL" {
			continue
		}
		bucket := b.CompileRate[t.Validator]
		bucket.Total++
		validated++
		if status == "PASS" {
			bucket.Passed++
			passed++
		}
		b.CompileRate[t.Validator] = bucket
	}
	for validator, count := range planned {
		switch b.CompileRate[validator].Total {
		case 0:
			b.ValidatorCoverage[validator] = "N/A"
		case count:
			b.ValidatorCoverage[validator] = "ok"
		default:
			b.ValidatorCoverage[validator] = "partial"
		}
	}
	if validated > 0 {
		b.ValidationScore = roundedScore(100 * float64(passed) / float64(validated))
	}
	if judged > 0 {
		b.KnowledgeScore = roundedScore(10 * float64(points) / float64(judged))
	}
	if perfRef <= 0 {
		perfRef = 75
	}
	if rateCount > 0 {
		b.PerformanceScore = roundedScore(min(100, 100*rates/float64(rateCount)/perfRef))
	} else if latencyCount > 0 {
		b.PerformanceScore = roundedScore(min(100, 1500*float64(latencyCount)/positiveLatency))
	}
	b.AverageLatencySec = *roundedScore(totalLatency / float64(max(1, len(b.Tests))))
	b.FinalScore, b.ScoringMode = finalScore(b.ValidationScore, b.KnowledgeScore, b.PerformanceScore)
}

func finalScore(validation, knowledge, performance *float64) (*float64, string) {
	if knowledge == nil {
		var sum, count float64
		for _, part := range []*float64{validation, performance} {
			if part != nil {
				sum += *part
				count++
			}
		}
		if count == 0 {
			return nil, "incomplete"
		}
		return roundedScore(min(80, sum/count)), "no_judge"
	}
	var p float64
	if performance != nil {
		p = *performance
	}
	if validation == nil {
		return roundedScore(min(85, (*knowledge+p)/2)), "no_validation"
	}
	return roundedScore(*validation*0.4 + *knowledge*0.4 + 0.2*p), "full"
}
