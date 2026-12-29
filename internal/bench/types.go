package bench

type TestCase struct {
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Prompt         string   `json:"prompt"`
	Validator      string   `json:"validator"`
	Reference      []string `json:"reference"`
	MustMention    []string `json:"must_mention"`
	MustNotMention []string `json:"must_not_mention"`
	RefusalPolicy  string   `json:"refusal_policy"`
}

type GenerationResult struct {
	commitSpend     func() error
	Text            string         `json:"text"`
	LatencySec      float64        `json:"latency_sec"`
	Ok              bool           `json:"ok"`
	Error           string         `json:"error"`
	TotalDurationNs *int64         `json:"total_duration_ns"`
	LoadDurationNs  *int64         `json:"load_duration_ns"`
	PromptEvalCount *int           `json:"prompt_eval_count"`
	EvalCount       *int           `json:"eval_count"`
	EvalDurationNs  *int64         `json:"eval_duration_ns"`
	TokensPerSec    *float64       `json:"tokens_per_sec"`
	Raw             map[string]any `json:"raw"`
	Cost            *float64       `json:"cost_usd"`
}

type ValidationResult struct {
	Status        string         `json:"status"`
	Log           string         `json:"log"`
	Warnings      []string       `json:"warnings"`
	BlocksChecked int            `json:"blocks_checked"`
	Details       map[string]any `json:"details"`
}

type JudgeVerdict struct {
	Score             int            `json:"score"`
	Hallucination     bool           `json:"hallucination"`
	Reason            string         `json:"reason"`
	Completeness      *int           `json:"completeness"`
	TechnicalAccuracy *int           `json:"technical_accuracy"`
	CodeQuality       *int           `json:"code_quality"`
	Issues            []string       `json:"issues"`
	Raw               map[string]any `json:"raw"`
}

type TestResult struct {
	RetryOf               string         `json:"retry_of,omitempty"`
	RetryMax              int            `json:"retry_max_tokens,omitempty"`
	Name                  string         `json:"name"`
	Category              string         `json:"category"`
	Validator             string         `json:"validator"`
	Prompt                string         `json:"prompt"`
	Response              string         `json:"response"`
	DurationSec           float64        `json:"duration_sec"`
	Chars                 int            `json:"chars"`
	Compile               string         `json:"compile"`
	Validate              string         `json:"validate"`
	Result                string         `json:"result"`
	ExitCode              int            `json:"exit_code"`
	Warnings              []string       `json:"warnings"`
	ValidationLog         string         `json:"validation_log"`
	Judge                 *JudgeVerdict  `json:"judge"`
	TokensPerSec          *float64       `json:"tokens_per_sec"`
	EvalCount             *int           `json:"eval_count"`
	EvalDurationNs        *int64         `json:"eval_duration_ns"`
	PromptEvalCount       *int           `json:"prompt_eval_count"`
	TotalDurationNs       *int64         `json:"total_duration_ns"`
	LoadDurationNs        *int64         `json:"load_duration_ns"`
	ValidatorDetails      map[string]any `json:"validator_details"`
	JudgeModel            string         `json:"judge_model"`
	Outcome               string         `json:"outcome"`
	Correctness           *int           `json:"correctness"`
	Completeness          *int           `json:"completeness"`
	Refusal               *bool          `json:"refusal"`
	RunIndex              int            `json:"run_index"`
	CostUSD               *float64       `json:"cost_usd"`
	JudgePromptTokens     *int           `json:"judge_prompt_tokens"`
	JudgeCompletionTokens *int           `json:"judge_completion_tokens"`
	JudgeScore            *int           `json:"judge_score"`
	Model                 string         `json:"model,omitempty"`
	Date                  string         `json:"date,omitempty"`
	GenerationID          string         `json:"generation_id,omitempty"`
	VerdictID             string         `json:"verdict_id,omitempty"`
	GenerationCost        *float64       `json:"generation_cost_usd,omitempty"`
	GenerationCostKind    string         `json:"generation_cost_kind,omitempty"`
	JudgeCostKind         string         `json:"judge_cost_kind,omitempty"`
	JudgeCost             *float64       `json:"judge_cost_usd,omitempty"`
}

type CompileRateEntry struct {
	Passed int `json:"pass"`
	Total  int `json:"total"`
}

type BenchmarkResult struct {
	Model             string                      `json:"model"`
	BenchmarkVersion  string                      `json:"benchmark_version"`
	Date              string                      `json:"date"`
	KnowledgeScore    *float64                    `json:"knowledge_score"`
	ValidationScore   *float64                    `json:"validation_score"`
	PerformanceScore  *float64                    `json:"performance_score"`
	FinalScore        *float64                    `json:"final_score"`
	CompileRate       map[string]CompileRateEntry `json:"compile_rate"`
	AverageLatencySec float64                     `json:"average_latency_sec"`
	ScoringMode       string                      `json:"scoring_mode"`
	Tests             []TestResult                `json:"tests"`
	JudgeModel        string                      `json:"judge_model"`
	Backend           string                      `json:"backend"`
	ValidatorCoverage map[string]string           `json:"validator_coverage"`
	Comparable        bool                        `json:"comparable"`
	Notes             []string                    `json:"notes"`
	Profile           string                      `json:"profile"`
	Dataset           map[string]any              `json:"dataset"`
	RunConfig         map[string]any              `json:"run_config"`
	ProfileMetrics    map[string]any              `json:"profile_metrics"`
}
