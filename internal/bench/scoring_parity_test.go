package bench

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// Fixtures produced by the Python implementation at the commit recorded in
// testdata/python.json. Compare JSON values so nil and zero cannot be confused.
func TestPythonScoringParity(t *testing.T) {
	data, err := os.ReadFile("testdata/python.json")
	if err != nil {
		t.Fatal(err)
	}
	var reference struct {
		Score []struct {
			V, K, P, Score *float64
			No             bool
			Mode           string
		}
		Verdicts []struct {
			Raw   json.RawMessage
			Score int
		}
		Profiles []struct {
			Outcomes []string
			Metrics  map[string]any
		}
	}
	if err := json.Unmarshal(data, &reference); err != nil {
		t.Fatal(err)
	}
	if len(reference.Score) != 128 || len(reference.Verdicts) != 18 || len(reference.Profiles) != 4 {
		t.Fatal("incomplete parity fixtures")
	}
	for i, tc := range reference.Score {
		if tc.No {
			tc.K = nil
		}
		score, mode := finalScore(tc.V, tc.K, tc.P)
		if !reflect.DeepEqual(score, tc.Score) || mode != tc.Mode {
			t.Errorf("score[%d]: got (%v, %s), want (%v, %s)", i, score, mode, tc.Score, tc.Mode)
		}
	}
	for _, tc := range reference.Verdicts {
		v, err := ParseJudge(string(tc.Raw))
		if err != nil || v.Score != tc.Score {
			t.Errorf("verdict %s: got %+v, error %v, want %d", tc.Raw, v, err, tc.Score)
		}
	}
	for i, tc := range reference.Profiles {
		var tests []TestResult
		for _, outcome := range tc.Outcomes {
			c, k := 8, 7
			tests = append(tests, TestResult{Outcome: outcome, DurationSec: 1.5, Correctness: &c, Completeness: &k})
		}
		raw, err := json.Marshal(ProfileAggregate(tests))
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(tc.Metrics, got) {
			t.Errorf("profiles[%d]: got %s, want %v", i, raw, tc.Metrics)
		}
	}
}
