package bench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func isMissing(err error) bool { return errors.Is(err, os.ErrNotExist) }
func stamp() string            { return time.Now().UTC().Format(time.DateTime) }
func (c Config) generationID(tc TestCase) string {
	return fingerprint([]any{tc, c.Model.Model, c.Model.Name, c.Model.URL, c.Model.Max, c.Temperature, c.Seed, c.Workers})
}
func (c Config) verdictID(tc TestCase, t TestResult) string {
	return fingerprint([]any{tc, t.Response, c.Judge.Model, c.Judge.Name, c.Judge.URL, c.Judge.Max, c.Temperature, c.Seed, JudgePrompt(tc, "")})
}
func (c Config) metadata(d Dataset) map[string]any {
	prompts := make([]string, 0, len(d.Cases))
	for _, tc := range d.Cases {
		if c.Profile != "" {
			prompts = append(prompts, ProfilePrompt(tc, ""))
		} else if tc.Validator == "none" {
			prompts = append(prompts, JudgePrompt(tc, ""))
		}
	}
	judgeID := fingerprint([]any{c.Judge.Name, c.Judge.Model, c.Judge.URL, c.Judge.Max, c.Temperature, c.Seed, prompts})
	return map[string]any{
		"model": c.Model.Model, "model_family": family(c.Model.Model), "backend": c.Model.Name,
		"max_tokens": c.Model.Max, "max_tokens_sent": c.Model.Max != 0, "seed": c.Seed, "seed_sent": c.Seed != nil, "temperature": c.Temperature, "temperature_sent": c.Temperature != nil,
		"timeout_sec": c.Timeout, "retries": c.Retries, "workers": c.Workers, "judge_model": c.Judge.Model, "judge_family": family(c.Judge.Model),
		"judge_backend": c.Judge.Name, "judge_config_sha256": judgeID, "judge_max_tokens": c.Judge.Max, "runs": c.Runs, "perf_ref": c.PerfRef, "llm_bench_version": Version, "dataset": d.Meta,
	}
}

type run struct {
	previous     [][]TestResult
	retrySource  string
	hasMissing   bool
	c            Config
	model, judge *client
	d            Dataset
	old          BenchmarkResult
	stored       []TestResult
}

func (r *run) prepare(ctx context.Context) error {
	c := r.c
	err := readJSON(filepath.Join(c.dir(), "benchmark.json"), &r.old)
	if err != nil && !isMissing(err) {
		return err
	}
	if r.old.Model != "" && r.old.Model != c.Model.Model {
		return errors.New("model directory belongs to a different model")
	}
	if c.RetryMissing {
		return r.prepareRetry()
	}
	needsModel, needsJudge := false, false
	if c.Rejudge && r.old.Dataset["sha256"] != nil && r.old.Dataset["sha256"] != r.d.Meta["sha256"] {
		return errors.New("stored dataset has changed, run test before re-judging")
	}
	r.stored = make([]TestResult, len(r.d.Cases))
	for i, tc := range r.d.Cases {
		var t TestResult
		if c.Profile == "" {
			err := readJSON(filepath.Join(c.dir(), tc.Name+".json"), &t)
			if err != nil && !isMissing(err) {
				return err
			}
			if t.Model != "" && t.Model != c.Model.Model {
				return errors.New("stored task belongs to a different model")
			}
			matches := t.Model == c.Model.Model && t.Name == tc.Name && t.Prompt == tc.Prompt && t.Validator == tc.Validator && t.Category == tc.Category && t.ExitCode == 0 && (strings.TrimSpace(t.Response) != "" || t.GenerationID != "")
			if c.Rejudge && matches && len(r.old.Tests) > 0 {
				// An interrupted fresh run may have replaced only some per-task files.
				if i >= len(r.old.Tests) {
					matches = false
				} else {
					old := r.old.Tests[i]
					matches = old.Name == t.Name && old.Response == t.Response && old.GenerationID == t.GenerationID &&
						old.Compile == t.Compile && old.Validate == t.Validate && old.DurationSec == t.DurationSec
				}
			}
			if c.Rejudge && tc.Validator != "none" && t.Compile != "PASS" && t.Compile != "FAIL" && t.Validate != "PASS" && t.Validate != "FAIL" {
				matches = false
			}
			if c.Rejudge && !matches {
				return fmt.Errorf("missing or stale answer for %s, run test first", tc.Name)
			}
			if !c.Rejudge && (c.Fresh || !matches || t.GenerationID != c.generationID(tc)) {
				t = TestResult{}
			}
		}
		if t.Name == "" {
			needsModel = true
		}
		if tc.Validator == "none" && !c.NoJudge && (t.Name == "" || strings.TrimSpace(t.Response) != "") {
			if c.Rejudge && !c.Force && t.Judge != nil && t.VerdictID != c.verdictID(tc, t) {
				return fmt.Errorf("different or unknown judge configuration for %s, use --force to replace verdicts", tc.Name)
			}
			if c.Force || t.Judge == nil || t.VerdictID != c.verdictID(tc, t) {
				t.Judge = nil
				needsJudge = true
			}
		}
		r.stored[i] = t
	}
	if !c.Rejudge {
		if err := CheckTools(ctx, r.d.Cases); err != nil {
			return err
		}
	}
	if needsJudge {
		if err := r.judge.check(ctx, 0); err != nil {
			return fmt.Errorf("judge unavailable: %w", err)
		}
	}
	if needsModel {
		if err := r.model.check(ctx, c.Budget); err != nil {
			return fmt.Errorf("model unavailable: %w", err)
		}
	}
	return nil
}

func (r *run) generate(ctx context.Context, tc TestCase, dir string, index int, parent string) (TestResult, error) {
	c := r.c
	g, e := r.model.generate(ctx, tc.Prompt)
	if e != nil {
		return TestResult{}, e
	}
	t := TestResult{Name: tc.Name, Prompt: tc.Prompt, Model: c.Model.Model, Date: stamp(), Category: tc.Category, Validator: tc.Validator, Compile: "N/A", Validate: "N/A", Result: "FAIL", Warnings: []string{}, RunIndex: index,
		Response: g.Text, Chars: utf8.RuneCountInString(g.Text), DurationSec: g.LatencySec, EvalCount: g.EvalCount, PromptEvalCount: g.PromptEvalCount, TokensPerSec: g.TokensPerSec, GenerationID: c.generationID(tc)}
	t.RetryOf = parent
	if c.RetryMissing && c.RetryMax > 0 && c.RetryMax != c.Model.Max {
		t.RetryMax = c.RetryMax
		t.GenerationID = c.savedGenerationID(tc, t)
	}
	t.GenerationCost, t.GenerationCostKind = price(g, c.Model)
	if !g.Ok {
		t.ExitCode = 1
		t.Warnings = append(t.Warnings, g.Error)
		t.ValidationLog = g.Error
	}
	if c.Profile != "" {
		checkpoint := struct {
			TestResult
			Dataset any     `json:"dataset_sha256"`
			OK      bool    `json:"generation_ok"`
			Latency float64 `json:"latency_sec"`
			Input   *int    `json:"prompt_tokens"`
			Output  *int    `json:"completion_tokens"`
		}{t, r.d.Meta["sha256"], g.Ok, g.LatencySec, g.PromptEvalCount, g.EvalCount}
		e = writeJSON(filepath.Join(dir, tc.Name+".answer.json"), checkpoint)
	} else {
		// Persist a paid answer before validating it or requesting a verdict.
		e = writeJSON(filepath.Join(dir, tc.Name+".json"), t)
	}
	if e == nil && g.commitSpend != nil {
		e = g.commitSpend()
	}
	return t, e
}

func (r *run) evaluate(ctx context.Context, tc TestCase, t *TestResult) error {
	c := r.c
	if c.Profile == "" && tc.Validator != "none" {
		t.Judge = nil
		t.JudgeModel = ""
		t.JudgeScore = nil
		if c.Rejudge || t.ExitCode != 0 {
			return nil
		}
		v, e := Validate(ctx, tc.Validator, t.Response)
		if e != nil {
			return e
		}
		t.Result = v.Status
		t.ValidationLog = v.Log
		t.ValidatorDetails = v.Details
		t.Warnings = append([]string{}, v.Warnings...)
		if tc.Validator == "go" {
			t.Compile = v.Status
		} else {
			t.Validate = v.Status
		}
		return nil
	}
	if c.NoJudge {
		t.Judge = nil
		t.JudgeModel = ""
		t.JudgeScore = nil
		t.VerdictID = ""
		t.JudgeCost = nil
		t.JudgeCostKind = ""
		t.JudgePromptTokens = nil
		t.JudgeCompletionTokens = nil
		t.Result = "N/A"
		return nil
	}
	raw := ""
	if t.ExitCode == 0 && strings.TrimSpace(t.Response) != "" && t.Judge == nil {
		prompt := JudgePrompt(tc, t.Response)
		if c.Profile != "" {
			prompt = ProfilePrompt(tc, t.Response)
		}
		g, e := r.judge.generate(ctx, prompt)
		if e != nil {
			return e
		}
		t.JudgeCost, t.JudgeCostKind = price(g, c.Judge)
		t.JudgePromptTokens = g.PromptEvalCount
		t.JudgeCompletionTokens = g.EvalCount
		if g.Ok {
			raw = g.Text
		} else {
			t.Warnings = append(t.Warnings, g.Error)
		}
		t.JudgeModel = c.Judge.Model
		t.VerdictID = c.verdictID(tc, *t)
	}
	if c.Profile != "" {
		ClassifyProfile(tc, t, raw)
		return nil
	}
	if t.ExitCode != 0 {
		return nil
	}
	if t.Judge == nil {
		switch {
		case strings.TrimSpace(t.Response) == "":
			t.Judge = &JudgeVerdict{Reason: "empty answer", Issues: []string{"empty answer"}}
		default:
			v, e := ParseJudge(raw)
			if e != nil {
				if c.Rejudge {
					return errors.New("judge failed or returned invalid JSON, keeping stored verdicts")
				}
				t.Result = "N/A"
				t.JudgeScore = nil
				t.Warnings = append(t.Warnings, "judge failure")
				return nil
			}
			t.Judge = v
		}
	}
	t.JudgeScore = &t.Judge.Score
	t.Result = "FAIL"
	if t.Judge.Score >= 5 {
		t.Result = "PASS"
	}
	return nil
}

// Only an interrupted, matching profile attempt is eligible for reuse.
// Completed series remain immutable, including every individual repeat.
func (r *run) profileAttempt(dir, marker string) (string, error) {
	type progress struct{ ID, Dir string }
	meta := r.c.metadata(r.d)
	delete(meta, "llm_bench_version")
	if r.c.RetryMissing {
		meta["retry_source"] = filepath.Base(r.retrySource)
		meta["retry_max_tokens"] = r.c.RetryMax
	}
	id := fingerprint([]any{meta, r.c.Model.URL, r.c.Judge.URL})
	var p progress
	if !r.c.Fresh {
		err := readJSON(marker, &p)
		if err != nil && !isMissing(err) {
			return "", err
		}
		// The initial Go candidate included the version and omitted the
		// judge fingerprint. Its profile prompts and checkpoint format match.
		meta["llm_bench_version"] = "0.1.1"
		delete(meta, "judge_config_sha256")
		legacy := fingerprint([]any{meta, r.c.Model.URL, r.c.Judge.URL})
		// The summary is committed before the pending marker is removed.
		// Never resume into an attempt already referenced by that summary.
		if p.Dir != "" && p.Dir == r.old.ProfileMetrics["attempt_dir"] {
			p = progress{}
		}
		if p.ID != "" && p.ID != id && p.ID != legacy && r.c.RetryMissing {
			return "", errors.New("a different profile attempt is pending, resume that run first")
		}
		if p.ID == id || p.ID == legacy {
			if filepath.Base(p.Dir) != p.Dir || !strings.HasPrefix(p.Dir, "attempt-") {
				return "", errors.New("invalid attempt path")
			}
			path := filepath.Join(dir, p.Dir)
			if st, e := os.Lstat(path); e != nil || !st.IsDir() {
				return "", errors.New("missing profile attempt")
			}
			return path, syncDir(dir)
		}
	}
	path, err := os.MkdirTemp(dir, "attempt-")
	if err != nil {
		return "", err
	}
	return path, writeJSON(marker, progress{id, filepath.Base(path)})
}

func (r *run) restoreRepeat(dir string, index int) error {
	for i, tc := range r.d.Cases {
		var t TestResult
		if err := readJSON(filepath.Join(dir, tc.Name+".json"), &t); err != nil && !isMissing(err) {
			return err
		}
		if t.Name == "" || t.ExitCode != 0 {
			// The paid answer is checkpointed before its verdict. A successful
			// checkpoint supersedes an older generation failure after a crash.
			var a TestResult
			if err := readJSON(filepath.Join(dir, tc.Name+".answer.json"), &a); err != nil && !isMissing(err) {
				return err
			}
			if a.Name != "" && (t.Name == "" || a.ExitCode == 0) {
				t = a
			}
		}
		if t.Name != "" && (t.Name != tc.Name || t.GenerationID != r.c.savedGenerationID(tc, t) || t.RunIndex != index) {
			return fmt.Errorf("invalid checkpoint for %s", tc.Name)
		}
		r.stored[i] = t
	}
	return nil
}

func (r *run) repeat(ctx context.Context, dir string, index int) ([]TestResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]TestResult, len(r.d.Cases))
	jobs := make(chan int, len(results))
	for i := range results {
		if r.c.RetryMissing {
			t := r.stored[i]
			if !missingEvaluation(t, r.c.Profile != "") {
				results[i] = t
				continue
			}
			if t.ExitCode != 0 {
				r.stored[i] = TestResult{}
			} else {
				t.Outcome = ""
				t.Judge = nil
				t.Warnings = []string{}
				r.stored[i] = t
			}
			if r.c.Profile == "" {
				r.stored[i].RetryOf = fingerprint(r.old.Tests[i])
			}
		}
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	for w := 0; w < min(r.c.Workers, len(results)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				tc := r.d.Cases[i]
				if r.c.progress != nil {
					r.c.progress(fmt.Sprintf("%d/%d %s [%d/%d]", i+1, len(results), tc.Name, index+1, r.c.Runs))
				}
				t := r.stored[i]
				var e error
				if t.Name == "" {
					t, e = r.generate(ctx, tc, dir, index, t.RetryOf)
				}
				if e == nil && (r.c.Profile == "" || t.Outcome == "") {
					e = r.evaluate(ctx, tc, &t)
				}
				if e == nil {
					t.CostUSD = nil
					if t.GenerationCost != nil && (t.JudgeCost != nil || t.JudgeModel == "") {
						x := *t.GenerationCost
						if t.JudgeCost != nil {
							x += *t.JudgeCost
						}
						t.CostUSD = &x
					}
					// A validation-only report should not evict an already paid verdict.
					if !r.c.Rejudge && (!r.c.NoJudge || r.stored[i].Judge == nil) {
						e = saveTest(dir, t)
					}
				}
				if e != nil {
					once.Do(func() { first = fmt.Errorf("%s: %w", tc.Name, e); cancel() })
					return
				}
				results[i] = t
			}
		}()
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	return results, ctx.Err()
}

func costTotals(b *BenchmarkResult, runs [][]TestResult) {
	for _, kind := range []string{"generation", "judge"} {
		sum, label := 0.0, ""
		for _, run := range runs {
			for _, t := range run {
				v, origin := t.GenerationCost, t.GenerationCostKind
				if kind == "judge" {
					if t.JudgeModel == "" {
						continue
					}
					v, origin = t.JudgeCost, t.JudgeCostKind
				}
				if v == nil {
					label = "unavailable"
					continue
				}
				sum += *v
				if label == "" || origin == "estimated" && label != "unavailable" {
					label = origin
				}
			}
		}
		if label == "" {
			label = "unavailable"
		}
		if label != "unavailable" {
			b.RunConfig[kind+"_cost_usd"] = sum
		}
		b.RunConfig[kind+"_cost_kind"] = label
	}
}

func (r *run) summary(runs [][]TestResult) BenchmarkResult {
	c := r.c
	b := BenchmarkResult{Model: c.Model.Model, Backend: c.Model.Name, BenchmarkVersion: Version, Date: stamp(), Tests: runs[0], JudgeModel: c.Judge.Model, Dataset: r.d.Meta, RunConfig: c.metadata(r.d), Comparable: true, Notes: []string{}}
	if c.Rejudge {
		if r.old.Backend != "" {
			b.Backend = r.old.Backend
			b.RunConfig["backend"] = b.Backend
		}
		for _, key := range []string{"max_tokens", "max_tokens_sent", "workers", "temperature", "temperature_sent", "seed", "seed_sent"} {
			if x, ok := r.old.RunConfig[key]; ok {
				b.RunConfig[key] = x
			}
		}
	}
	costTotals(&b, runs)
	Score(&b, c.NoJudge, c.PerfRef)
	reject := func(note string) { b.Comparable = false; b.Notes = append(b.Notes, note) }
	for _, run := range runs {
		if slices.ContainsFunc(run, func(t TestResult) bool { return t.RetryMax > 0 }) {
			reject("generation cap changed for missing answers")
			break
		}
	}
	if !c.NoJudge && family(c.Model.Model) == family(c.Judge.Model) {
		reject("same-family judge")
	}
	if c.Profile != "" {
		b.Profile = Profile
		b.FinalScore = nil
		b.ScoringMode = "profile"
		b.ProfileMetrics = ProfileMetrics(runs)
		evaluated, planned, infra := EvaluationCounts(b.ProfileMetrics)
		if infra > 0 || evaluated != planned {
			reject(fmt.Sprintf("incomplete profile: %d/%d evaluated (%d INFRA_ERROR)", evaluated, planned, infra))
		}
		return b
	}
	if b.ScoringMode != "full" {
		reject("incomplete scoring mode: " + b.ScoringMode)
	}
	if c.Rejudge && (len(r.old.Tests) != len(b.Tests) || r.old.RunConfig["workers"] == nil) {
		reject("missing generation snapshot")
	}
	if c.Workers > 1 || c.Rejudge && r.old.RunConfig["workers"] != float64(1) {
		reject("parallel requests may affect performance")
	}
	judges, tens, reused := 0, 0, 0
	incomplete, otherJudge := false, false
	for i, t := range b.Tests {
		if r.stored[i].Name != "" {
			reused++
		}
		if t.ExitCode != 0 || t.Result == "N/A" || c.Rejudge && t.GenerationID == "" {
			incomplete = true
		}
		if t.Validator == "none" && !c.NoJudge {
			if t.Judge == nil {
				incomplete = true
				continue
			}
			if t.JudgeModel != c.Judge.Model || t.VerdictID != c.verdictID(r.d.Cases[i], t) {
				otherJudge = true
			}
			judges++
			if t.Judge.Score >= 10 {
				tens++
			}
		}
	}
	if reused > 0 {
		b.Notes = append(b.Notes, fmt.Sprintf("%d saved answers reused", reused))
	}
	if judges > 0 && tens*5 > judges*2 {
		reject("over 40% perfect verdicts, possible judge bias")
	}
	if incomplete {
		reject("incomplete evaluation or missing provenance")
	}
	if otherJudge {
		reject("stored verdicts from another or unknown judge configuration")
	}
	return b
}

func Run(ctx context.Context, c Config) (BenchmarkResult, error) {
	var empty BenchmarkResult
	d, e := loadDataset(c.Profile, c.Tests)
	if e != nil {
		return empty, e
	}
	if c.Budget > 0 {
		lock, e := lockDir(c.Root)
		if e != nil {
			return empty, e
		}
		defer lock.Close()
	}
	dir := c.dir()
	lock, e := lockDir(dir)
	if e != nil {
		return empty, e
	}
	defer lock.Close()
	r := run{c: c, d: d, model: newClient(c.Model, c), judge: newClient(c.Judge, c)}
	if e := r.prepare(ctx); e != nil {
		return empty, e
	}
	if c.RetryMissing && !r.hasMissing {
		if c.Profile == "" {
			// Recover a summary left behind by a successfully checkpointed retry.
			for _, t := range r.old.Tests {
				if missingEvaluation(t, false) {
					b := r.summary(r.previous)
					return b, saveReports(dir, b)
				}
			}
		}
		return r.old, nil
	}
	var attempt string
	marker := filepath.Join(dir, ".pending-profile.json")
	if c.Profile != "" {
		attempt, e = r.profileAttempt(dir, marker)
		if e != nil {
			return empty, e
		}
	}
	runs := make([][]TestResult, c.Runs)
	for i := range runs {
		dest := dir
		if attempt != "" {
			dest = filepath.Join(attempt, fmt.Sprintf("repeat-%02d", i+1))
			if e = makeResultDir(dest); e != nil {
				return empty, e
			}
			if e = r.restoreRepeat(dest, i); e != nil {
				return empty, e
			}
			if c.RetryMissing {
				if e = r.seedRetry(dest, i); e != nil {
					return empty, e
				}
			}
		}
		if c.RetryMissing {
			if err := r.checkRetry(ctx); err != nil {
				return empty, err
			}
		}
		runs[i], e = r.repeat(ctx, dest, i)
		if e != nil {
			return empty, e
		}
	}
	// A failed replacement judgment leaves all prior verdicts intact.
	if c.Rejudge {
		for _, t := range runs[0] {
			if err := saveTest(dir, t); err != nil {
				return empty, err
			}
		}
	}
	b := r.summary(runs)
	if attempt != "" {
		b.ProfileMetrics["attempt_dir"] = filepath.Base(attempt)
		for _, t := range b.Tests {
			if e = saveTest(dir, t); e != nil {
				return empty, e
			}
		}
		path := filepath.Join(dir, "stability.json")
		if c.Runs > 1 {
			metrics := make([]map[string]any, c.Runs)
			for i, run := range runs {
				metrics[i] = ProfileAggregate(run)
			}
			e = writeJSON(path, map[string]any{"dataset": b.Dataset, "runs": metrics, "stability": b.ProfileMetrics["stability"], "evaluation": b.ProfileMetrics["evaluation"]})
		} else {
			e = removeOptional(path)
		}
		if e != nil {
			return empty, e
		}
	}
	if e = saveReports(dir, b); e == nil && attempt != "" {
		e = removeOptional(marker)
	}
	return b, e
}
