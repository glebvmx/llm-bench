package bench

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"
)

type runReport struct {
	BenchmarkResult
	Cards, Summary, Validation, Knowledge, Performance []reportRow
	ProfileSections                                    []reportSection
	TestRows                                           []reportTest
	Failed, Warnings                                   []string
	Coverage, Throughput                               string
}

type reportTest struct {
	TestResult
	Status, Overall, Knowledge, Time, Speed, Language string
}

func (t reportTest) Blocks() []string { return extractBlocks(t.Validator, t.Response) }

func (t reportTest) Stages() string {
	if len(t.ValidatorDetails) == 0 {
		return ""
	}
	// Preserve provider diagnostics, detailed validation stages and the
	// profile judge's reference signals, including new fields in older runs.
	details, err := json.MarshalIndent(t.ValidatorDetails, "", "  ")
	if err != nil {
		return "Stage breakdown unavailable"
	}
	return string(details)
}

func (t reportTest) JudgeRows() []reportRow {
	var rows []reportRow
	if j := t.Judge; j != nil {
		rows = append(rows, reportRow{"Score", t.Knowledge}, reportRow{"Hallucination", reportYesNo(j.Hallucination)}, reportRow{"Reason", j.Reason})
		if j.Completeness != nil {
			rows = append(rows, reportRow{"Completeness", fmt.Sprint(*j.Completeness)})
		}
		if j.TechnicalAccuracy != nil {
			rows = append(rows, reportRow{"Technical accuracy", fmt.Sprint(*j.TechnicalAccuracy)})
		}
		if j.CodeQuality != nil {
			rows = append(rows, reportRow{"Code quality", fmt.Sprint(*j.CodeQuality)})
		}
		for _, issue := range j.Issues {
			rows = append(rows, reportRow{"Issue", issue})
		}
	}
	if t.Outcome != "" {
		rows = append(rows, reportRow{"Outcome", t.Outcome})
		if t.Correctness != nil {
			rows = append(rows, reportRow{"Correctness", fmt.Sprint(*t.Correctness)})
		}
		if t.Completeness != nil {
			rows = append(rows, reportRow{"Completeness", fmt.Sprint(*t.Completeness)})
		}
		if t.Refusal != nil {
			rows = append(rows, reportRow{"Refusal", reportYesNo(*t.Refusal)})
		}
	}
	if t.JudgeModel != "" {
		rows = append(rows, reportRow{"Judge model", t.JudgeModel})
	}
	return rows
}

func reportYesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func failureDescription(t TestResult) string {
	var causes []string
	if t.Compile == "FAIL" {
		causes = append(causes, "compile")
	}
	if t.Validate == "FAIL" {
		causes = append(causes, "validate")
	}
	if t.Judge != nil && t.Judge.Score < 5 {
		causes = append(causes, fmt.Sprintf("judge=%d", t.Judge.Score))
	}
	if t.ExitCode != 0 {
		causes = append(causes, "generation")
	}
	if t.Outcome != "" {
		causes = append(causes, t.Outcome)
	}
	if len(causes) == 0 {
		causes = append(causes, "see details")
	}
	return fmt.Sprintf("%s (%s): %s", t.Name, t.Category, strings.Join(causes, ", "))
}

func newReport(b BenchmarkResult) runReport {
	r := runReport{BenchmarkResult: b, Throughput: "n/a", ProfileSections: profileSections(b.ProfileMetrics)}
	r.Summary = []reportRow{
		{"Model", b.Model}, {"Benchmark version", b.BenchmarkVersion},
		{"Date", b.Date}, {"Backend", b.Backend},
	}
	if b.JudgeModel != "" {
		r.Summary = append(r.Summary, reportRow{"Judge model", b.JudgeModel})
	}
	if name := reportString(b.RunConfig, "judge_backend"); name != "" {
		r.Summary = append(r.Summary, reportRow{"Judge backend", name})
	}
	if hash, _ := b.RunConfig["judge_config_sha256"].(string); validReportSHA256(hash) {
		r.Summary = append(r.Summary, reportRow{"Judge configuration SHA-256", hash})
	}
	for _, cost := range []struct{ key, label string }{{"generation", "Generation cost"}, {"judge", "Judge cost"}} {
		kind := reportString(b.RunConfig, cost.key+"_cost_kind")
		if kind != "" {
			value := metricString(b.RunConfig[cost.key+"_cost_usd"], "$%.6f")
			r.Summary = append(r.Summary, reportRow{cost.label, value + " (" + kind + ")"})
		}
	}
	if b.Profile != "" {
		r.Summary = append(r.Summary, reportRow{"Profile", b.Profile})
	}
	if hash := reportString(b.Dataset, "sha256"); hash != "" {
		r.Summary = append(r.Summary, reportRow{"Dataset SHA-256", hash})
	}
	if v := metricNumber(b.RunConfig["perf_ref"]); v != nil {
		r.Summary = append(r.Summary, reportRow{"Reference tok/s", reportScore(v)})
	}
	r.Summary = append(r.Summary, reportRow{"Scoring mode", b.ScoringMode}, reportRow{"Comparable", reportYesNo(b.Comparable)}, reportRow{"Tests", fmt.Sprint(len(b.Tests))})
	if b.Profile == "" {
		r.Summary = append(r.Summary, reportRow{"Final score", reportScore(b.FinalScore)})
	} else {
		r.Summary = append(r.Summary, reportRow{"Evaluated / planned", evaluationLabel(b.ProfileMetrics)})
		if len(metricBlock(b.ProfileMetrics, "stability")) > 0 {
			r.Summary = append(r.Summary, reportRow{"Per-test details", "First repeat only"})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(b.CompileRate)) {
		v := b.CompileRate[name]
		r.Validation = append(r.Validation, reportRow{name, fmt.Sprintf("%d/%d", v.Passed, v.Total)})
	}
	var coverage []string
	for _, k := range slices.Sorted(maps.Keys(b.ValidatorCoverage)) {
		coverage = append(coverage, k+"="+b.ValidatorCoverage[k])
	}
	r.Coverage = strings.Join(coverage, ", ")
	var slow, fast *TestResult
	var latency, speed float64
	var timed, sampled int
	seen := map[string]bool{}
	for i := range b.Tests {
		t := &b.Tests[i]
		d := reportTest{TestResult: *t, Time: fmt.Sprintf("%.2fs", t.DurationSec), Speed: reportScore(t.TokensPerSec), Overall: t.Result, Knowledge: "N/A"}
		switch t.Validator {
		case "go":
			d.Language, d.Status = "go", t.Compile
		case "kubernetes":
			d.Language, d.Status = "yaml", t.Validate
		case "terraform":
			d.Language, d.Status = "hcl", t.Validate
		}
		if d.Status == "" {
			d.Status = "N/A"
		}
		if t.Outcome != "" {
			d.Overall = t.Outcome
		}
		if t.Judge != nil {
			d.Knowledge = fmt.Sprintf("%d/10", t.Judge.Score)
		}
		if (t.Validator == "none" || t.Validator == "") && b.Profile == "" {
			r.Knowledge = append(r.Knowledge, reportRow{t.Name, d.Knowledge})
		}
		if t.DurationSec > 0 {
			latency += t.DurationSec
			timed++
			if slow == nil || t.DurationSec > slow.DurationSec {
				slow = t
			}
			if fast == nil || t.DurationSec < fast.DurationSec {
				fast = t
			}
			if t.TokensPerSec != nil && *t.TokensPerSec > 0 {
				speed += *t.TokensPerSec
				sampled++
			}
		}
		if t.Result == "FAIL" {
			r.Failed = append(r.Failed, failureDescription(*t))
		}
		for _, w := range t.Warnings {
			line := t.Name + ": " + w
			if !seen[line] {
				r.Warnings = append(r.Warnings, line)
				seen[line] = true
			}
		}
		r.TestRows = append(r.TestRows, d)
	}
	if sampled > 0 {
		r.Throughput = reportScore(speed / float64(sampled))
	}
	if timed > 0 {
		r.Performance = []reportRow{
			{"Average latency", fmt.Sprintf("%.2fs", latency/float64(timed))},
			{"Average tokens/sec", r.Throughput},
			{"Slowest test", fmt.Sprintf("%s (%.2fs)", slow.Name, slow.DurationSec)},
			{"Fastest test", fmt.Sprintf("%s (%.2fs)", fast.Name, fast.DurationSec)},
		}
	}
	if b.Profile != "" {
		r.Cards = []reportRow{{"Evaluated / planned", evaluationLabel(b.ProfileMetrics)}, {"PASS", profilePassLabel(b.ProfileMetrics)}}
	} else {
		r.Cards = []reportRow{{"Final", reportScore(b.FinalScore)}, {"Validation", reportScore(b.ValidationScore)}, {"Knowledge", reportScore(b.KnowledgeScore)}, {"Performance", reportScore(b.PerformanceScore)}}
	}
	r.Cards = append(r.Cards, reportRow{"Avg tok/s", r.Throughput})
	return r
}

func terminalText(text string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) && c != '\n' && c != '\t' {
			return -1
		}
		return c
	}, text)
}

func consoleSection(out *strings.Builder, title string, rows []reportRow) {
	fmt.Fprintf(out, "======== %s ========\n", title)
	for _, row := range rows {
		fmt.Fprintf(out, "  %-23s %s\n", row.Label+":", row.Value)
	}
	out.WriteByte('\n')
}

// RenderConsole includes the leaderboard only for matching full-suite runs.
func RenderConsole(b BenchmarkResult, resultsRoot string) string {
	r := newReport(b)
	var out strings.Builder
	consoleSection(&out, "Summary", r.Summary)
	if b.Profile == "" {
		consoleSection(&out, "Validation (objective tools)", append(r.Validation, reportRow{"Score", reportScore(b.ValidationScore)}))
		consoleSection(&out, "Knowledge (judge, text tasks only)", append(r.Knowledge, reportRow{"Score", reportScore(b.KnowledgeScore)}))
	}
	consoleSection(&out, "Performance", append(r.Performance, reportRow{"Score", reportScore(b.PerformanceScore)}))
	for _, s := range r.ProfileSections {
		consoleSection(&out, s.Title, s.Rows)
	}
	out.WriteString("======== Tests ========\n")
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "Test\tCategory\tTime\tValidation\tKnowledge\tOverall")
	for _, t := range r.TestRows {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", t.Name, t.Category, t.Time, t.Status, t.Knowledge, t.Overall)
	}
	table.Flush()
	list := func(label string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&out, "\n%s:\n", label)
		for _, line := range lines {
			fmt.Fprintf(&out, "  - %s\n", line)
		}
	}
	list("Failed", r.Failed)
	list("Notes", r.Notes)
	list("Warnings", r.Warnings)
	if board := renderLeaderboard(b, resultsRoot); board != "" {
		out.WriteByte('\n')
		out.WriteString(board)
	}
	return terminalText(out.String())
}

var mdEscape = strings.NewReplacer("\\", "\\\\", "|", "\\|", "[", "\\[", "]", "\\]", "*", "\\*", "`", "&#96;", "\n", " ", "\r", " ")

func mdText(s string) string { return mdEscape.Replace(html.EscapeString(s)) }

// Code fences must survive nested model output and literal runs of backticks.
func writeFence(out *strings.Builder, lang, body string) {
	n, run := 3, 0
	for _, c := range body {
		if c == '`' {
			run++
			n = max(n, run+1)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", n)
	fmt.Fprintf(out, "%s%s\n%s", fence, lang, body)
	if !strings.HasSuffix(body, "\n") {
		out.WriteByte('\n')
	}
	fmt.Fprintf(out, "%s\n\n", fence)
}

func writeRows(out *strings.Builder, rows []reportRow) {
	for _, r := range rows {
		fmt.Fprintf(out, "- **%s:** %s\n", mdText(r.Label), mdText(r.Value))
	}
	out.WriteByte('\n')
}

func writeDetails(out *strings.Builder, t reportTest) {
	fmt.Fprintf(out, "### `%s`\n\n", mdText(t.Name))
	writeRows(out, []reportRow{
		{"Category", t.Category}, {"Validator", t.Validator}, {"Duration", t.Time}, {"Tokens/sec", t.Speed},
		{"Exit code", fmt.Sprint(t.ExitCode)}, {"Validation", t.Status}, {"Knowledge", t.Knowledge}, {"Performance", t.Time}, {"Overall", t.Overall},
	})
	out.WriteString("#### Prompt\n\n")
	writeFence(out, "", t.Prompt)
	out.WriteString("#### Full model response\n\n")
	writeFence(out, "", t.Response)
	if t.Language != "" {
		out.WriteString("#### Extracted code blocks\n\n")
		blocks := t.Blocks()
		if len(blocks) == 0 {
			out.WriteString("_No matching code blocks extracted_\n\n")
		}
		for i, code := range blocks {
			fmt.Fprintf(out, "**Block %d/%d**\n\n", i+1, len(blocks))
			writeFence(out, t.Language, code)
		}
	}
	if stages := t.Stages(); stages != "" {
		out.WriteString("#### Validation stages\n\n")
		writeFence(out, "json", stages)
	}
	if t.Language != "" || t.ValidationLog != "" {
		out.WriteString("#### Full validation output (stdout + stderr)\n\n")
		writeFence(out, "", t.ValidationLog)
	}
	if judge := t.JudgeRows(); len(judge) > 0 {
		out.WriteString("#### Judge\n\n")
		writeRows(out, judge)
	}
	if len(t.Warnings) > 0 {
		out.WriteString("#### Warnings\n\n")
		for _, w := range t.Warnings {
			fmt.Fprintf(out, "- %s\n", mdText(w))
		}
	}
	out.WriteString("\n---\n\n")
}

// RenderMarkdown includes prompts and complete responses, even on failure.
func RenderMarkdown(b BenchmarkResult) string {
	r := newReport(b)
	var out strings.Builder
	out.WriteString("# LLM Bench Report\n\n## Summary\n\n")
	writeRows(&out, r.Summary)
	if b.Profile == "" {
		out.WriteString("## Validation (objective tools)\n\n")
		writeRows(&out, r.Validation)
		if len(r.Validation) == 0 {
			out.WriteString("_No artifact tests_\n\n")
		}
		if r.Coverage != "" {
			fmt.Fprintf(&out, "Coverage: %s\n\n", mdText(r.Coverage))
		}
		fmt.Fprintf(&out, "**Validation score:** %s\n\n## Knowledge (judge, text tasks only)\n\n", reportScore(b.ValidationScore))
		writeRows(&out, r.Knowledge)
		if len(r.Knowledge) == 0 {
			out.WriteString("_No knowledge tests_\n\n")
		}
		fmt.Fprintf(&out, "**Knowledge score:** %s\n\n", reportScore(b.KnowledgeScore))
	}
	out.WriteString("## Performance\n\n")
	writeRows(&out, r.Performance)
	fmt.Fprintf(&out, "**Performance score:** %s\n\n", reportScore(b.PerformanceScore))
	if len(r.ProfileSections) > 0 {
		out.WriteString("## Profile metrics\n\n")
		for _, s := range r.ProfileSections {
			fmt.Fprintf(&out, "### %s\n\n", s.Title)
			writeRows(&out, s.Rows)
		}
	}
	out.WriteString("## Tests overview\n\n| Test | Category | Time | Validation | Knowledge | Overall |\n|------|----------|------|------------|-----------|---------|\n")
	for _, t := range r.TestRows {
		fmt.Fprintf(&out, "| %s | %s | %s | %s | %s | %s |\n", mdText(t.Name), mdText(t.Category), t.Time, mdText(t.Status), t.Knowledge, mdText(t.Overall))
	}
	list := func(label string, lines []string) {
		fmt.Fprintf(&out, "\n## %s\n\n", label)
		if len(lines) == 0 {
			out.WriteString("_None_\n")
		}
		for _, line := range lines {
			fmt.Fprintf(&out, "- %s\n", mdText(line))
		}
	}
	list("Failed tests", r.Failed)
	if len(r.Notes) > 0 {
		list("Notes", r.Notes)
	}
	list("Warnings", r.Warnings)
	out.WriteString("\n## Test details\n\n")
	for _, t := range r.TestRows {
		writeDetails(&out, t)
	}
	return out.String()
}
