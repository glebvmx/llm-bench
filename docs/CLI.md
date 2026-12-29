# CLI reference

[Documentation](README.md) · [First run](getting-started.md) · [Troubleshooting](troubleshooting.md)

Run `./llm-bench` from the source checkout after `make build`. Use
`llm-bench` if the verified executable is on your PATH. The wrapper starts
`build/llm-bench` and keeps the current working directory.

| Command | What it does |
|---|---|
| [`test MODEL [JUDGE_MODEL] [options]`](#test) | Generate answers and evaluate them |
| [`judge MODEL JUDGE_MODEL [options]`](#judge) | Evaluate saved written answers |
| [`compare A.json B.json`](#compare) | Compare two saved reports offline |
| `--version` | Print the CLI version |

Use `--help` at the top level or after a command. Options can precede or
follow model IDs. A command-line flag overrides its environment setting.

## test

Validate a configuration before making API calls. This example reads the
embedded [main suite](benchmark.md) and exits without generating answers.

```bash
./llm-bench test z-ai/glm-5.2 --backend openrouter --no-judge --check-config
```

### Shared options for test and judge

| Option | Behavior or default |
|---|---|
| `--backend NAME` | Generator backend, default `openrouter` |
| `--base-url URL` | Override the generator API base including the version path |
| `--judge MODEL` | Judge ID. Takes precedence over a positional judge ID, which takes precedence over `LLM_BENCH_JUDGE` |
| `--judge-backend NAME` | Defaults to the generator backend |
| `--judge-base-url URL` | Override the judge API base. See [endpoint selection](#model-backends) |
| `--allow-same-family-judge` | Permit a different model in the same family and mark the run unranked |
| `--tests PATH` | Load a [custom JSON task array](benchmark.md#custom-suites) |
| `--results-dir DIR` | Root for per-model reports and saved answers. Defaults to `results` |
| `--timeout SECONDS` | Limit each HTTP request. Default 300, maximum 86,400 |
| `--retries N` | Retry chat requests after HTTP 429. Default 2, range 0–20 |
| `--openrouter-budget USD` | Limit OpenRouter generation. Default 0 leaves limits to the provider |
| `--keys-stdin` | Read two credential lines from a trusted pipe for the [supported endpoints](#credentials-and-costs) |
| `--check-config` | Check arguments, settings and dataset offline. Skips the sandbox, saved results and API availability checks |
| `--log-json` | Write task progress as JSON lines to stderr. The summary stays on stdout |

### Test options

| Option | Behavior or default |
|---|---|
| `--workers N` | Concurrent tasks. Default 1, range 1–256. Use 1 for comparable main scores |
| `--no-judge` | Skip written grading in the main suite. The score is capped at 80 and excluded from ranking |
| `--profile SPEC` | Select a versioned profile or a dataset directory |
| `--runs N` | Repeat a profile. Default 1, range 1–10,000 |
| `--fresh` | Ignore cached work. Main-suite results can be overwritten |
| `--retry-missing` | Retry gaps in a saved series and preserve completed evaluations |
| `--retry-max-tokens N` | With `--retry-missing`, set a positive output cap for missing generations only |

A regular main-suite run reuses compatible generations and verdicts.
It checks saved artifacts again. A change to the task, generator model,
backend, endpoint, output limit, temperature, seed or worker count can
require a new answer. Use a separate directory for independent experiments.

### Profiles

`--profile defensive-security` selects the newest bundled version.
Use `--profile defensive-security@1.0.0` to pin it, or pass an explicit
directory such as `./datasets/defensive-security/1.0.0`. The manifest pins
the SHA-256 of the task file. Profiles require a judge and reject
`--tests` and `--no-judge`.

After an interruption, repeat the same command to resume a matching pending
attempt. After completion, another ordinary profile run starts a new attempt.
Each additional repeat generates new answers. See the
[profile guide](profiles/defensive-security.md) for outcomes and stability.

### Retry missing evaluations

Use CLI 0.1.4 or later. Append `--retry-missing` to the original `test`
command when a saved report has gaps. Keep the results root, dataset,
generation and judge settings, performance reference and repeat count.
The CLI requires per-task files and the judge fingerprint from 0.1.2 or
later. Keep all attempt directories for profiles.

| Saved state | Work performed |
|---|---|
| Generation failed | Generate and evaluate the missing answer |
| Answer saved, verdict missing | Send the saved answer to the judge |
| Answer saved, validation missing | Run the relevant validator |
| Completed pass or failure | Skip the task, including a low grade or a hallucination verdict |
| All evaluations complete | No API calls |

A profile repair preserves the previous attempt. A retry cannot use
`--fresh` or `--no-judge`. If a model reached its output limit without an
answer, add `--retry-max-tokens 32768` to raise the cap for missing
generations. The judge keeps its original limit. A series that uses a
different generation cap becomes ineligible for ranking.

### Choosing a judge

Specify an independent judge or use `--no-judge` for a main-suite run.
Self-judging is always rejected. See [judge configuration](judges.md)
for examples, regrading and comparability.

### Model backends

| Backend | Default API base |
|---|---|
| `openrouter` | `https://openrouter.ai/api/v1` |
| `openai`, `vllm` | `http://127.0.0.1:8000/v1` |
| `lmstudio` | `http://127.0.0.1:1234/v1` |
| `teamorouter` | `https://api.teamorouter.com/v1` |

If both judge backend and judge URL are omitted, the judge inherits the
generator backend and URL. Setting the judge backend explicitly selects
its default URL unless you also specify a judge URL. See the
[model guide](models.md) for local and hosted configurations.

### Credentials and costs

Review both destinations before supplying credentials. Include the scheme
and API version path. URLs with embedded credentials, query parameters or
fragments are rejected. Authenticated requests require HTTPS outside
loopback and bypass environment proxies. The CLI does not follow redirects.

- The generator reads `LLM_BENCH_API_KEY`. At a backend's default URL,
  `OPENAI_API_KEY` is the fallback, including for local defaults.
- The judge reads `LLM_BENCH_JUDGE_API_KEY`. The default `teamorouter`
  endpoint also accepts `TEAMOROUTER_API_KEY`. If neither supplies a key
  and both URLs match, the judge can reuse the generator key.
- `--keys-stdin` accepts only the default `openrouter` generator and
  `teamorouter` judge endpoints. A trusted secret reader must supply the
  generator key and judge key on separate lines in that order. This flag
  reads both lines even with `--check-config`.

Keep secrets out of command arguments, files, prompts, traces and logs.
See [credential handling](../SECURITY.md#credentials-and-data).

For a positive `--openrouter-budget`, use the standard OpenRouter endpoint,
one worker and a priced text model. Set `LLM_BENCH_MAX_TOKENS` within the
context window. Use a dedicated key with a non-resetting limit no higher
than the requested budget. If judging, use a separate backend, endpoint and
credential. The judge has a separate bill.

Keep one results root per shared budget. Before each generation, the CLI
reserves an upper bound in `openrouter-spend.json` at that root. A successful
response settles the reservation after the answer is saved. An unresolved
cost stops generation. [Reconcile usage](troubleshooting.md#unsettled-cost)
before resuming. A report can replace earlier verdict costs on retry.
Preserve prior reports when accounting for every paid attempt.

### Batch runs

`make benchmark-all` and `make benchmark-moe` use
[the batch script](../scripts/run_all_models.sh). The script requires
`LLM_BENCH_API_KEY` and checks the default judge credential separately.
It runs `--check-config` for every model before starting the first one.
A command failure stops the batch. Inspect each [report](reports.md) for
missing evaluations, even when all commands exit successfully.

| Setting | Direct `test` | Batch script |
|---|---|---|
| Judge | Specify a judge or `--no-judge` | `claude-opus-5-6` with backend `teamorouter` |
| Timeout | 300 seconds | 600 seconds |
| Output limits | Provider defaults if unset | 8,192 tokens each |
| Generation budget | 0 | USD 10 shared across models |
| Workers | 1 by default | Fixed at 1 |
| Results root | `--results-dir` | `RESULTS_DIR`, default `results` |

Override batch defaults using the corresponding environment settings.
The script runs from the checkout root and writes logs under
`_batch/` within the results root. Use `make report` to list saved HTML files.

#### MoE models from the FreeToken paper

`make benchmark-moe` selects GLM 5.2, DeepSeek V4 Flash 0731 and
Qwen3.6 35B A3B. Run `./scripts/run_all_models.sh --moe --list` to preview
their IDs offline. The [model guide](models.md#batch-selection) shows
how to run both suites.

## judge

`./llm-bench judge MODEL JUDGE_MODEL [options]` grades stored written
answers from the main suite. It uses the existing tool results. Keep the
original `--results-dir` and `--tests` settings. Use `--force` to replace
existing verdicts, including when changing the judge. The CLI checks for
stale answers before regrading. See [regrading](judges.md#regrade-saved-answers).

## compare

```bash
./llm-bench compare results/z-ai_glm-5.2/benchmark.json \
  results/google_gemma-4-31b-it/benchmark.json
```

Both files need a `tests` array. Only matching, complete main-suite runs
can produce a winner. A warning explains incompatible runs. Profile
comparisons show pass statistics across repeats and never declare a winner.
See [reports](reports.md) and [scoring](architecture.md#scoring).

## Environment

Use the following names in the process environment. See
[credentials](#credentials-and-costs) for API keys and
[batch runs](#batch-runs) for script-specific defaults.

| Variable | Meaning |
|---|---|
| `LLM_BENCH_BASE_URL`, `LLM_BENCH_JUDGE_BASE_URL` | Generator and judge API bases |
| `LLM_BENCH_JUDGE`, `LLM_BENCH_JUDGE_BACKEND` | Judge ID and backend |
| `LLM_BENCH_ALLOW_SAME_FAMILY_JUDGE` | Allow unranked same-family judging |
| `LLM_BENCH_MAX_TOKENS`, `LLM_BENCH_JUDGE_MAX_TOKENS` | Output limits. An unspecified judge limit inherits the generator limit |
| `LLM_BENCH_TEMPERATURE`, `LLM_BENCH_SEED` | Sampling parameters sent to both endpoints when set |
| `LLM_BENCH_TIMEOUT`, `LLM_BENCH_RETRIES` | Per-request timeout and HTTP 429 retry limit |
| `LLM_BENCH_WORKERS`, `LLM_BENCH_PERF_REF` | Concurrent tasks and throughput reference, default 75 tokens/s |
| `LLM_BENCH_PROFILE`, `LLM_BENCH_RUNS` | Profile selection and repeats |
| `LLM_BENCH_OPENROUTER_BUDGET` | Generator ceiling in USD |
| `LLM_BENCH_PRICE_IN`, `LLM_BENCH_PRICE_OUT` | Generator input and output prices in USD per million tokens |
| `LLM_BENCH_JUDGE_PRICE_IN`, `LLM_BENCH_JUDGE_PRICE_OUT` | Judge input and output prices in the same units |
| `LLM_BENCH_SANDBOX_DIR`, `LLM_BENCH_DOCKER_SUDO` | [Validator cache and Docker access](../sandbox/README.md) |

## Exit status

`0` means the command completed. Check evaluation counts and
`comparable` before using a score. `1` indicates a runtime or report
error. `2` covers invalid arguments or configuration, including a dataset
that fails `--check-config`.
