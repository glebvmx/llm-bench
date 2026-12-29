package bench

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/pflag"
)

var endpoints = map[string]string{
	"openrouter":  "https://openrouter.ai/api/v1",
	"teamorouter": "https://api.teamorouter.com/v1",
	"openai":      "http://127.0.0.1:8000/v1",
	"vllm":        "http://127.0.0.1:8000/v1",
	"lmstudio":    "http://127.0.0.1:1234/v1",
}

type endpoint struct {
	Name, Model, URL string
	key              string
	In, Out          *float64
	Max              int
}
type Config struct {
	RetryMax                                           int
	RetryMissing                                       bool
	CheckConfig                                        bool
	Model, Judge                                       endpoint
	NoJudge, AllowSame, Fresh, Force, Rejudge, LogJSON bool
	Runs, Workers, Retries                             int
	Timeout, PerfRef, Budget                           float64
	Temperature                                        *float64
	Seed                                               *int
	Profile, Tests, Root                               string
	progress                                           func(string)
}

func env(k, def string) string {
	if s := os.Getenv("LLM_BENCH_" + k); s != "" {
		return s
	}
	return def
}

func configure(args []string, stdin io.Reader, w io.Writer) (Config, error) {
	c := Config{Rejudge: args[0] == "judge"}
	f := pflag.NewFlagSet("llm-bench "+args[0], pflag.ContinueOnError)
	f.SetOutput(w)
	f.Usage = func() {
		fmt.Fprintf(w, "Usage: llm-bench %s MODEL [JUDGE_MODEL] [options]\n", args[0])
		f.PrintDefaults()
	}
	f.StringVar(&c.Model.Name, "backend", "openrouter", "openai, vllm, lmstudio, openrouter or teamorouter")
	f.StringVar(&c.Model.URL, "base-url", env("BASE_URL", ""), "OpenAI-compatible base URL")
	f.StringVar(&c.Judge.Name, "judge-backend", env("JUDGE_BACKEND", ""), "judge provider")
	f.StringVar(&c.Judge.URL, "judge-base-url", env("JUDGE_BASE_URL", ""), "judge base URL")
	f.StringVar(&c.Judge.Model, "judge", env("JUDGE", ""), "judge model")
	f.StringVar(&c.Tests, "tests", "", "custom suite JSON")
	f.StringVar(&c.Root, "results-dir", "results", "results root")
	f.Float64Var(&c.Timeout, "timeout", 300, "seconds per request")
	f.Float64Var(&c.Budget, "openrouter-budget", 0, "shared OpenRouter ceiling in USD (0 uses provider limits)")
	f.IntVar(&c.Retries, "retries", 2, "retries after rejection by rate limiter")
	f.BoolVar(&c.CheckConfig, "check-config", false, "validate flags and dataset without contacting providers or writing results")
	f.BoolVar(&c.LogJSON, "log-json", false, "structured progress on stderr")
	f.BoolVar(&c.AllowSame, "allow-same-family-judge", false, "allow same family (unranked)")
	keys := f.Bool("keys-stdin", false, "read model and judge keys on two separate lines from stdin")
	if c.Rejudge {
		f.BoolVar(&c.Force, "force", false, "replace existing verdicts")
		c.Workers = 1
		c.Runs = 1
	} else {
		f.BoolVar(&c.NoJudge, "no-judge", false, "skip knowledge scoring")
		f.IntVar(&c.RetryMax, "retry-max-tokens", 0, "override the token cap for missing generations only (unranked)")
		f.BoolVar(&c.RetryMissing, "retry-missing", false, "retry only missing evaluations in a saved benchmark")
		f.BoolVar(&c.Fresh, "fresh", false, "ignore cached answers")
		f.StringVar(&c.Profile, "profile", env("PROFILE", ""), "dataset name, name@version or directory")
		f.IntVar(&c.Runs, "runs", 1, "profile repeats")
		f.IntVar(&c.Workers, "workers", 1, "concurrent tasks")
	}
	for name, k := range map[string]string{"runs": "RUNS", "workers": "WORKERS", "timeout": "TIMEOUT", "retries": "RETRIES", "allow-same-family-judge": "ALLOW_SAME_FAMILY_JUDGE", "openrouter-budget": "OPENROUTER_BUDGET"} {
		if v := env(k, ""); v != "" && f.Lookup(name) != nil {
			if f.Set(name, v) != nil {
				return c, fmt.Errorf("invalid LLM_BENCH_%s", k)
			}
		}
	}
	if err := f.Parse(args[1:]); err != nil {
		return c, err
	}
	if f.NArg() < 1 || f.NArg() > 2 {
		return c, errors.New("expected MODEL and optionally JUDGE_MODEL")
	}
	c.Model.Model = f.Arg(0)
	if f.NArg() == 2 && !f.Changed("judge") {
		c.Judge.Model = f.Arg(1)
	}
	if c.NoJudge {
		c.Judge.Model = ""
	}
	if c.Model.Model == "" || (!c.NoJudge && c.Judge.Model == "") {
		return c, errors.New("model and judge required (or use --no-judge)")
	}
	if c.RetryMax < 0 || c.RetryMax > 0 && !c.RetryMissing {
		return c, errors.New("--retry-max-tokens requires --retry-missing and a positive value")
	}
	if c.RetryMissing && (c.NoJudge || c.Fresh) {
		return c, errors.New("--retry-missing cannot be combined with --no-judge or --fresh")
	}
	if c.Profile != "" && (c.NoJudge || c.Tests != "") {
		return c, errors.New("--profile needs a judge and its own dataset")
	}
	if c.Profile == "" && c.Runs != 1 {
		return c, errors.New("--runs is for profiles")
	}
	if c.Model.Model == c.Judge.Model || (!c.NoJudge && !c.AllowSame && family(c.Model.Model) == family(c.Judge.Model)) {
		return c, errors.New("use an independent judge from a different model family")
	}
	var err error
	c.PerfRef, err = strconv.ParseFloat(env("PERF_REF", "75"), 64)
	positive := func(v float64) bool { return v > 0 && !math.IsInf(v, 0) }
	if err != nil || !positive(c.PerfRef) || !positive(c.Timeout) || c.Timeout > 86400 || c.Workers < 1 || c.Workers > 256 || c.Runs < 1 || c.Runs > 10000 || c.Retries < 0 || c.Retries > 20 || c.Budget != 0 && !positive(c.Budget) {
		return c, errors.New("invalid benchmark limits")
	}
	for k, out := range map[string]**float64{"TEMPERATURE": &c.Temperature, "PRICE_IN": &c.Model.In, "PRICE_OUT": &c.Model.Out, "JUDGE_PRICE_IN": &c.Judge.In, "JUDGE_PRICE_OUT": &c.Judge.Out} {
		if raw := env(k, ""); raw != "" {
			v, e := strconv.ParseFloat(raw, 64)
			if e != nil || v != 0 && !positive(v) {
				return c, fmt.Errorf("invalid LLM_BENCH_%s", k)
			}
			*out = &v
		}
	}
	if raw := env("SEED", ""); raw != "" {
		i, e := strconv.Atoi(raw)
		if e != nil {
			return c, errors.New("invalid seed")
		}
		c.Seed = &i
	}
	for k, out := range map[string]*int{"MAX_TOKENS": &c.Model.Max, "JUDGE_MAX_TOKENS": &c.Judge.Max} {
		if raw := env(k, ""); raw != "" {
			v, e := strconv.Atoi(raw)
			if e != nil || v <= 0 {
				return c, fmt.Errorf("invalid LLM_BENCH_%s", k)
			}
			*out = v
		}
	}
	if c.Judge.Max == 0 {
		c.Judge.Max = c.Model.Max
	}
	if c.Judge.Name == "" {
		c.Judge.Name = c.Model.Name
		if c.Judge.URL == "" {
			c.Judge.URL = c.Model.URL
		}
	}
	for _, ep := range []*endpoint{&c.Model, &c.Judge} {
		if endpoints[ep.Name] == "" {
			return c, errors.New("unknown backend")
		}
		if ep.URL == "" {
			ep.URL = endpoints[ep.Name]
		}
		if !strings.Contains(ep.URL, "://") {
			ep.URL = "http://" + ep.URL
		}
		ep.URL = strings.TrimRight(ep.URL, "/")
		u, e := url.Parse(ep.URL)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return c, errors.New("invalid endpoint URL")
		}
	}
	if *keys {
		if c.Model.URL != endpoints["openrouter"] || c.Judge.URL != endpoints["teamorouter"] || c.Model.Name != "openrouter" || c.Judge.Name != "teamorouter" {
			return c, errors.New("stdin keys require standard OpenRouter and TeamoRouter endpoints")
		}
		sc := bufio.NewScanner(stdin)
		if !sc.Scan() {
			return c, errors.New("missing model key")
		}
		c.Model.key = strings.TrimSpace(sc.Text())
		if !sc.Scan() {
			return c, errors.New("missing judge key")
		}
		c.Judge.key = strings.TrimSpace(sc.Text())
		if c.Model.key == "" || c.Judge.key == "" {
			return c, errors.New("empty credentials")
		}
	} else {
		c.Model.key = env("API_KEY", "")
		if c.Model.key == "" && c.Model.URL == endpoints[c.Model.Name] {
			c.Model.key = os.Getenv("OPENAI_API_KEY")
		}
		c.Judge.key = env("JUDGE_API_KEY", "")
		if c.Judge.key == "" && c.Judge.Name == "teamorouter" && c.Judge.URL == endpoints["teamorouter"] {
			c.Judge.key = os.Getenv("TEAMOROUTER_API_KEY")
		}
		if c.Judge.key == "" && c.Judge.URL == c.Model.URL {
			c.Judge.key = c.Model.key
		}
	}
	for _, ep := range []endpoint{c.Model, c.Judge} {
		u, _ := url.Parse(ep.URL)
		if ep.key != "" && u.Scheme != "https" && !net.ParseIP(u.Hostname()).IsLoopback() && !strings.EqualFold(u.Hostname(), "localhost") {
			return c, errors.New("credentials require HTTPS or a loopback endpoint")
		}
	}
	if c.Budget > 0 && (c.Workers != 1 || c.Model.Name != "openrouter" || c.Model.URL != endpoints["openrouter"] || (!c.NoJudge && (c.Judge.Name == "openrouter" || strings.EqualFold(c.Judge.URL, c.Model.URL) || c.Model.key != "" && c.Judge.key == c.Model.key))) {
		return c, errors.New("budget mode requires one OpenRouter generator worker and an independent judge backend")
	}
	return c, nil
}

func Main(ctx context.Context, args []string, stdin io.Reader, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: llm-bench test MODEL [options] | judge MODEL JUDGE [options] | compare A.json B.json")
		return 0
	}
	switch args[0] {
	case "--version":
		fmt.Fprintln(out, Version)
		return 0
	case "compare":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Fprintln(out, "Usage: llm-bench compare A.json B.json")
			return 0
		}
		if len(args) != 3 {
			fmt.Fprintln(stderr, "expected two benchmark.json paths")
			return 2
		}
		text, e := Compare(args[1], args[2])
		if e != nil {
			fmt.Fprintln(stderr, e)
			return 1
		}
		fmt.Fprintln(out, text)
		return 0
	case "test", "judge":
	default:
		fmt.Fprintln(stderr, "unknown command")
		return 2
	}
	c, e := configure(args, stdin, stderr)
	if errors.Is(e, pflag.ErrHelp) {
		return 0
	}
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	if c.CheckConfig {
		if _, err := loadDataset(c.Profile, c.Tests); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}
	var mu sync.Mutex
	c.progress = func(s string) {
		mu.Lock()
		defer mu.Unlock()
		if c.LogJSON {
			_ = json.NewEncoder(stderr).Encode(map[string]string{"task": s})
		} else {
			fmt.Fprintln(stderr, s)
		}
	}
	b, e := Run(ctx, c)
	if e != nil {
		fmt.Fprintln(stderr, "Error:", e)
		return 1
	}
	fmt.Fprintln(out, RenderConsole(b, c.Root))
	for _, name := range []string{"report.md", "report.html", "benchmark.json"} {
		fmt.Fprintln(out, filepath.Join(c.dir(), name))
	}
	return 0
}

func (c Config) dir() string {
	dir := filepath.Join(c.Root, modelDir(c.Model.Model))
	if c.Profile != "" {
		dir = filepath.Join(dir, Profile)
	}
	return dir
}
