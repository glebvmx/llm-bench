# LLM Bench CLI

Run `make build` in the checkout and invoke `./llm-bench`. The wrapper
uses `build/llm-bench` and leaves your working directory intact. If the verified
binary is on your PATH, use `llm-bench` directly. Built-in datasets travel
with the executable. The default result directory is `results` under your
working directory. Each command accepts `--help`.

| Command | Purpose |
|---|---|
| `test MODEL [JUDGE_MODEL] [options]` | Generate, validate and score answers |
| `judge MODEL JUDGE_MODEL [options]` | Judge stored text answers from a default-suite run |
| `compare A.json B.json` | Compare measurements from two benchmark JSON files |
| `--version` | Print the benchmark version |

## test

[Prepare the sandbox](../sandbox/README.md) on a dedicated Linux/amd64 host
for suites with Go, Terraform or Kubernetes tasks. The following paid
example needs credentials for both providers. See [security](../SECURITY.md).

```bash
export LLM_BENCH_MAX_TOKENS=8192
export LLM_BENCH_JUDGE_MAX_TOKENS=8192

./llm-bench test google/gemma-4-31b-it \
  --backend openrouter --workers 1 --openrouter-budget 10 \
  --judge claude-opus-5-6 --judge-backend teamorouter
```

Use `--tests PATH` to load a custom JSON task array or `--results-dir DIR`
for a separate experiment. The default suite can reuse compatible answers
and verdicts. Changes to the prompt or generation configuration invalidate
the cached answer. Artifact validators check reused answers again.
`--fresh` ignores the cache. Preserve historical runs in a separate directory
before overwriting output.

`--workers N` sets concurrency. Start with one worker for timing comparisons.
`--timeout SECONDS` limits each API call and `--retries N` controls retries.
`--log-json` writes structured progress to stderr.

### Profiles

```bash
./llm-bench test google/gemma-4-31b-it \
  --profile defensive-security@1.0.0 --runs 3 \
  --judge claude-opus-5-6 --judge-backend teamorouter
```

Each repeat generates new answers and incurs additional usage. Choose
`defensive-security`, the versioned name above, or a directory such as
`./datasets/defensive-security/1.0.0`. The manifest pins the SHA-256 of
`tests.json`. Profiles require a judge and reject `--no-judge` and `--tests`.

Results go to `results/<model>/defensive-security/`. An interrupted profile
resumes from saved answers and completed verdicts when the configuration
matches. Use `--fresh` to start a separate attempt. Completed runs always
remain in their attempt directories. With multiple repeats,
`stability.json` includes the distribution of outcomes by task and the mean,
standard deviation, minimum and maximum of the headline metrics. Evaluation
counts span all repeats. An infrastructure error in any repeat marks the
series incomplete. See the [profile rubric](profiles/defensive-security.md).

### Retry missing evaluations

Append `--retry-missing` to the original `test` command after a run that
produced a report with missing evaluations. Keep the results directory,
model, judge, generation settings, dataset and repeat count unchanged.
This option requires the per-task files and judge fingerprint from 0.1.2
or later. It cannot be combined with `--fresh` or `--no-judge`.

- A generation error requests only the missing answer and its evaluation.
- A judge failure sends the saved answer back to the judge.
- Completed tasks skip generation, validation and judging. This includes
  failed validations, low scores and hallucination verdicts.
- A profile repair creates a new attempt and preserves the prior repeats.
  A series without gaps makes no API calls.
- The spend journal includes previous OpenRouter attempts. Preserve the
  original report to account for judge calls replaced by a successful retry.

If the provider exhausted the output limit without returning an answer,
`--retry-max-tokens N` can set a different cap for missing generations.
The CLI records the override and excludes mixed-limit runs from rankings.
The original judge limit still applies.

### Choosing a judge

Pass `--judge MODEL`, a positional judge model or `LLM_BENCH_JUDGE`.
Choose an independent model from a different family and pin it across a
comparison. Keep its output budget high enough for a complete JSON verdict.
The default suite sends only text tasks to the judge.

The CLI rejects self-judging. `--allow-same-family-judge` permits a different
model from the same family and excludes the run from ranking.
`--no-judge` skips knowledge scoring in the default suite and preserves any cached
verdicts for reuse. Such scores
are capped at 80 and excluded from the leaderboard.

### Model backends

| Backend | Default base URL |
|---|---|
| `openrouter` | `https://openrouter.ai/api/v1` |
| `teamorouter` | `https://api.teamorouter.com/v1` |
| `openai`, `vllm` | `http://127.0.0.1:8000/v1` |
| `lmstudio` | `http://127.0.0.1:1234/v1` |

`--backend` defaults to `openrouter`. Override the endpoint with `--base-url`.
The judge uses the model backend by default. Use `--judge-backend` and
`--judge-base-url` to configure it separately. Supply only trusted endpoints,
including the API version path, without credentials, query parameters or
fragments.

For [Ollama](https://docs.ollama.com/api/openai-compatibility), set `MODEL`
to a locally installed model tag and omit any hosted provider key from the
environment.

```bash
./llm-bench test "$MODEL" --backend openai \
  --base-url http://127.0.0.1:11434/v1 --no-judge
```

### Credentials and costs

Requests carrying credentials require HTTPS except on loopback. They
connect directly and ignore proxy environment variables.
Use `LLM_BENCH_API_KEY` for generation and `LLM_BENCH_JUDGE_API_KEY`
for the judge. At default endpoints, `OPENAI_API_KEY` is the model fallback. The TeamoRouter
judge at its default endpoint also accepts `TEAMOROUTER_API_KEY`. The generation credential can
be reused for a judge at the same URL. A custom URL receives the configured
credential, so review the destination before running.

For the standard OpenRouter generator and TeamoRouter judge endpoints,
`--keys-stdin` reads two lines from a trusted secret reader, model key first
and judge key second. Disable shell tracing. Avoid placing keys in command
arguments, logs, files or prompts.

`--openrouter-budget USD` caps OpenRouter generation across the experiment.
Use the standard OpenRouter endpoint, a priced text model, a positive
`LLM_BENCH_MAX_TOKENS`, one worker and a separate judge backend. The
OpenRouter key needs a dedicated, non-resetting spending limit no higher
than the requested budget. Zero leaves spending limits to the provider.

Before a request, the CLI reserves a conservative upper bound in
`<results-dir>/openrouter-spend.json`. It settles that reservation using
the provider's reported cost. An unresolved request stops the run. Reconcile
the provider's usage with the ledger before retrying. Keep the same result
root for all models sharing a budget.

Judge usage is accounted for separately. Reports distinguish provider-reported
costs from estimates. Prices supplied through the environment are USD per
million tokens. Missing prices mean that a cost may be unavailable.

### Batch runs

`make benchmark-all` runs the eight models in
[run_all_models.sh](../scripts/run_all_models.sh) sequentially, with a shared
USD 10 OpenRouter generation budget by default. Use
`LLM_BENCH_OPENROUTER_BUDGET` to change it. The default judge is
`claude-opus-5-6` on TeamoRouter. Set `LLM_BENCH_JUDGE` and
`LLM_BENCH_JUDGE_BACKEND` to choose a different judge. Check the supported
model IDs and both providers' spending limits before starting a batch.

The batch uses `--check-config` to check flags, datasets and judge family
for every selected model before making any paid requests. This offline
check cannot confirm provider access or availability. It requires CLI
0.1.3 or later. The batch stops on the first command failure. `RESULTS_DIR` sets the shared
results root and defaults to `results`. Batch logs go under `_batch/` in
that directory. `make report` lists saved HTML reports.

#### MoE models from the FreeToken paper

`make benchmark-moe` selects the three models evaluated in the
[FreeToken paper](https://arxiv.org/html/2608.16157v1). The shorter DeepSeek
ID selects the April checkpoint. This batch pins the July revision cited
in the paper.

| Model | OpenRouter ID |
|---|---|
| Qwen3.6 35B A3B | `qwen/qwen3.6-35b-a3b` |
| DeepSeek V4 Flash 0731 | `deepseek/deepseek-v4-flash-0731` |
| GLM 5.2 | `z-ai/glm-5.2` |

Preview either selection without credentials or API calls.

```bash
./scripts/run_all_models.sh --list
./scripts/run_all_models.sh --moe --list
```

With both providers configured, the following commands run the default
suite and one defensive profile repeat for each of the three models.
A fresh set of runs uses 252 generation calls and up to 123 judge
calls before retries.

```bash
make benchmark-moe
LLM_BENCH_PROFILE=defensive-security@1.0.0 LLM_BENCH_RUNS=1 make benchmark-moe
```

OpenRouter measures hosted inference. Its timing includes the network and
provider queue. To measure a local FreeToken deployment, select the model ID
advertised by the server's `/v1/models` endpoint. In a shell without hosted
generation credentials, run the following for each loaded model.

```bash
curl -fsS http://127.0.0.1:1919/v1/models
./llm-bench test "$LOCAL_MODEL_ID" --backend openai \
  --base-url http://127.0.0.1:1919/v1 --openrouter-budget 0 --results-dir results-local \
  --judge claude-opus-5-6 --judge-backend teamorouter
```

Set `LOCAL_MODEL_ID` to the advertised ID first. The remote judge still
requires separate credentials and incurs usage charges.

## judge

```bash
./llm-bench judge google/gemma-4-31b-it claude-opus-5-6 \
  --judge-backend teamorouter
./llm-bench judge google/gemma-4-31b-it gpt-6.3-astra \
  --judge-backend teamorouter --force
```

Use the original `--results-dir` and `--tests` if customized. A re-judge
uses stored model answers and leaves artifact checking to the recorded
tool results. Use `--force` to replace verdicts when switching judge models
or settings. The CLI rejects a mix of answers from interrupted reruns. Save a separate copy
of the first experiment before replacing verdicts if comparing judges.
If a judge call fails during re-judging, all prior verdicts remain in place.
A stale response to a changed task must be regenerated with `test`.

## compare

```bash
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

Both reports must contain a `tests` array. A winner requires full, comparable
default-suite runs with matching dataset SHA-256, judge model, judge
backend, judge configuration fingerprint and performance reference. Legacy files with unknown provenance
show available measurements and a warning. Profiles show evaluation counts
and PASS statistics across repeats. Their other metrics describe the first
repeat. Profiles never produce an overall winner.

## Environment

Command flags override the corresponding environment settings.

| Variable | Meaning |
|---|---|
| `LLM_BENCH_BASE_URL`, `LLM_BENCH_JUDGE_BASE_URL` | Model and judge endpoints |
| `LLM_BENCH_JUDGE`, `LLM_BENCH_JUDGE_BACKEND` | Judge model ID and backend |
| `LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE` | Permit unranked same-family judging |
| `LLM_BENCH_MAX_TOKENS`, `LLM_BENCH_JUDGE_MAX_TOKENS` | Output limits. Judge inherits the model cap when omitted |
| `LLM_BENCH_TEMPERATURE`, `LLM_BENCH_SEED` | Sampling parameters, sent when specified |
| `LLM_BENCH_TIMEOUT`, `LLM_BENCH_RETRIES` | Request timeout in seconds and retry limit |
| `LLM_BENCH_WORKERS`, `LLM_BENCH_PERF_REF` | Concurrent tasks and reference throughput in tokens/s |
| `LLM_BENCH_PROFILE`, `LLM_BENCH_RUNS` | Dataset profile and repeat count |
| `LLM_BENCH_OPENROUTER_BUDGET` | Generation ceiling in USD |
| `LLM_BENCH_PRICE_IN`, `LLM_BENCH_PRICE_OUT` | Model input and output prices |
| `LLM_BENCH_JUDGE_PRICE_IN`, `LLM_BENCH_JUDGE_PRICE_OUT` | Judge input and output prices |
| `LLM_BENCH_SANDBOX_DIR`, `LLM_BENCH_DOCKER_SUDO` | [Sandbox cache and Docker access](../sandbox/README.md) |

See [architecture and scoring](architecture.md) for the scoring rules and
[requirements](../README.md#requirements) for setup.
