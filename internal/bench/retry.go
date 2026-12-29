package bench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A negative verdict or a validator FAIL is a measurement, not a transient error.
func missingEvaluation(t TestResult, profile bool) bool {
	if t.Name == "" || t.ExitCode != 0 {
		return true
	}
	if profile {
		return t.Outcome == "" || t.Outcome == "INFRA_ERROR"
	}
	switch t.Validator {
	case "none":
		return t.Judge == nil
	case "go":
		return t.Compile != "PASS" && t.Compile != "FAIL"
	default:
		return t.Validate != "PASS" && t.Validate != "FAIL"
	}
}

func (c Config) savedGenerationID(tc TestCase, t TestResult) string {
	if t.RetryMax > 0 {
		c.Model.Max = t.RetryMax
	}
	return c.generationID(tc)
}

func (r *run) prepareRetry() error {
	c, b := r.c, r.old
	profile := c.Profile != ""
	if b.Model != c.Model.Model || b.Backend != c.Model.Name || len(b.Tests) != len(r.d.Cases) ||
		b.Dataset["sha256"] != r.d.Meta["sha256"] || b.JudgeModel != c.Judge.Model ||
		b.RunConfig["judge_config_sha256"] != c.metadata(r.d)["judge_config_sha256"] ||
		b.RunConfig["perf_ref"] != c.PerfRef || b.RunConfig["runs"] != float64(c.Runs) || b.RunConfig["max_tokens"] != float64(c.Model.Max) || (b.Profile != "") != profile {
		return errors.New("retry requires a saved benchmark with matching dataset, model, judge settings and repeat count")
	}
	if profile {
		base, _ := b.ProfileMetrics["attempt_dir"].(string)
		if !strings.HasPrefix(base, "attempt-") || filepath.Base(base) != base {
			return errors.New("invalid saved profile attempt")
		}
		r.retrySource = filepath.Join(c.dir(), base)
		if info, e := os.Lstat(r.retrySource); e != nil || !info.IsDir() {
			return errors.New("missing saved profile attempt")
		}
	}
	r.previous = make([][]TestResult, c.Runs)
	for index := range r.previous {
		dir := c.dir()
		if profile {
			dir = filepath.Join(r.retrySource, fmt.Sprintf("repeat-%02d", index+1))
		}
		r.previous[index] = make([]TestResult, len(r.d.Cases))
		for i, tc := range r.d.Cases {
			var t TestResult
			if err := readJSON(filepath.Join(dir, tc.Name+".json"), &t); err != nil {
				return err
			}
			// Only a repair of a gap in this exact summary may supersede it.
			if index == 0 {
				old := b.Tests[i]
				if fingerprint(t) != fingerprint(old) && (profile || !missingEvaluation(old, false) || t.RetryOf != fingerprint(old)) {
					return fmt.Errorf("saved answer for %s no longer matches the completed series", tc.Name)
				}
			}
			if t.Name != tc.Name || t.Model != c.Model.Model || t.Prompt != tc.Prompt || t.Validator != tc.Validator ||
				t.GenerationID != c.savedGenerationID(tc, t) || t.RunIndex != index ||
				t.JudgeModel != "" && (t.JudgeModel != c.Judge.Model || t.VerdictID != c.verdictID(tc, t)) {
				return fmt.Errorf("incompatible saved result for %s", tc.Name)
			}
			if missingEvaluation(t, profile) {
				r.hasMissing = true
			}
			r.previous[index][i] = t
		}
	}
	r.stored = slices.Clone(r.previous[0])
	return nil
}

// Check the services required by this repeat only after recovering checkpoints.
func (r *run) checkRetry(ctx context.Context) error {
	c := r.c
	var tools []TestCase
	needsModel, needsJudge := false, false
	for i, t := range r.stored {
		if !missingEvaluation(t, c.Profile != "") {
			continue
		}
		if t.Name == "" || t.ExitCode != 0 {
			needsModel = true
		}
		tc := r.d.Cases[i]
		if tc.Validator == "none" {
			needsJudge = true
		} else {
			tools = append(tools, tc)
		}
	}
	if err := CheckTools(ctx, tools); err != nil {
		return err
	}
	if needsJudge {
		if err := r.judge.check(ctx, 0); err != nil {
			return fmt.Errorf("judge unavailable: %w", err)
		}
	}
	if needsModel {
		if c.RetryMax > 0 {
			r.model.ep.Max = c.RetryMax
		}
		if err := r.model.check(ctx, c.Budget); err != nil {
			return fmt.Errorf("model unavailable: %w", err)
		}
	}
	return nil
}

// Seed a new attempt with original checkpoints. Never modify an archived repeat.
func (r *run) seedRetry(dir string, index int) error {
	original := filepath.Join(r.retrySource, filepath.Base(dir))
	for i, tc := range r.d.Cases {
		t := r.previous[index][i]
		if r.stored[i].Name != "" && (r.stored[i].Outcome != "" || missingEvaluation(t, true)) {
			continue
		}
		if t.ExitCode != 0 {
			continue
		}
		answer := tc.Name + ".answer.json"
		data, err := os.ReadFile(filepath.Join(original, answer))
		if err != nil {
			return err
		}
		if err = atomicWrite(filepath.Join(dir, answer), data); err != nil {
			return err
		}
		if !missingEvaluation(t, true) {
			if err = saveTest(dir, t); err != nil {
				return err
			}
		}
		r.stored[i] = t
	}
	return nil
}
