package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var judgeThoughts = regexp.MustCompile(`(?is)<think>.*?(?:</think>|$)`)

// Each top-level object is inspected once. This handles fences, arrays and
// quoted braces without treating nested objects as independent verdicts.
func verdictObject(raw, field string) map[string]any {
	text := judgeThoughts.ReplaceAllString(raw, "")
	var last, withReason map[string]any
	depth, start := 0, 0
	quoted, escaped := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quoted {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = depth > 0
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth > 0 {
				continue
			}
			var obj map[string]any
			if json.Unmarshal([]byte(text[start:i+1]), &obj) != nil {
				continue
			}
			if _, ok := obj[field]; !ok {
				continue
			}
			last = obj
			if _, ok := obj["reason"]; ok {
				withReason = obj
			}
		}
	}
	if field == "score" && withReason != nil {
		return withReason
	}
	return last
}

func judgeNumber(v any) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func judgeInt(v any, fallback int) int {
	if n, ok := judgeNumber(v); ok {
		return int(min(10, max(0, n)))
	}
	return fallback
}

func judgeBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "1", "yes":
			return true
		}
	}
	return false
}

func judgeReason(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func judgeStrings(raw any) []string {
	values, ok := raw.([]any)
	if !ok {
		values = []any{raw}
	}
	out := []string{}
	for _, v := range values {
		if text := judgeReason(v); text != "" {
			out = append(out, text)
		}
	}
	return out
}

// ParseJudge normalizes the 0–10 knowledge rubric. Infrastructure errors
// remain distinguishable from a valid score of zero.
func ParseJudge(raw string) (*JudgeVerdict, error) {
	obj := verdictObject(raw, "score")
	if obj == nil {
		return nil, errors.New("failed to parse judge JSON with required score field")
	}
	score := judgeInt(obj["score"], 0)
	issues := judgeStrings(obj["issues"])
	if n, ok := judgeNumber(obj["score"]); !ok || n < 0 || n > 10 {
		issues = append(issues, fmt.Sprintf("invalid score in judge output: %v (clamped)", obj["score"]))
		score = min(score, 5)
	}
	reason := judgeReason(obj["reason"])
	if reason == "" {
		reason = judgeReason(obj["reasoning"])
	}
	if reason == "" {
		issues = append(issues, "missing judge reason")
		score = min(score, 4)
		reason = "insufficient judge rationale"
	}
	hall := obj["hallucination"]
	if hall == nil {
		hall = obj["hallucinations"]
	}
	if judgeBool(hall) {
		issues = append(issues, "hallucination flagged by judge")
		score = min(score, 3)
	}
	if score <= 7 && len(issues) == 0 {
		issues = append(issues, "unspecified issues for mid/low score")
	}
	completeness := judgeInt(obj["completeness"], score)
	accuracy := judgeInt(obj["technical_accuracy"], score)
	v := &JudgeVerdict{
		Score: score, Hallucination: judgeBool(hall), Reason: reason, Issues: issues, Raw: obj,
		Completeness: &completeness, TechnicalAccuracy: &accuracy,
	}
	if obj["code_quality"] != nil {
		quality := judgeInt(obj["code_quality"], 0)
		v.CodeQuality = &quality
	}
	return v, nil
}

// Preserve caps for the legacy validator-aware rubric. The standard suite
// sends only text-only tasks to the judge.
func applyValidatorCap(v *JudgeVerdict, validator, status string) {
	if validator == "none" || validator == "" {
		return
	}
	var limit int
	switch status {
	case "FAIL":
		limit = 6
	case "N/A":
		limit = 5
	default:
		return
	}
	note := fmt.Sprintf("validator %s %s", validator, status)
	if v.Score > limit {
		v.Score = limit
		note = fmt.Sprintf("score capped at %d due to %s validator %s", limit, validator, status)
	}
	v.Issues = append(v.Issues, note)
}
