# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Restore the five-model Claude Opus 5.5 results alongside the separate
  Claude Opus 5.6 comparison in the README and on GitHub Pages. Check
  coverage against the full OpenRouter batch in CI.
- Show the 29 December 2026 results for GLM 5.2, Gemma 4 31B IT,
  DeepSeek V4 Flash 0731 and Qwen3.6 35B A3B in the README. Mark runs
  that used a higher token limit for missing answers.
- Organize [documentation](docs/README.md) around running, evaluating
  and troubleshooting the Go CLI. Separate archived studies from current results.
- Migrate `test`, `judge` and `compare` to a single Go CLI. Both built-in
  datasets ship with the binary. Existing JSON reports remain readable.
- Move generated Go execution, Terraform and Kubernetes validation into
  disposable offline Docker containers. The default suite requires
  [sandbox preparation](sandbox/README.md) on Linux/amd64.
- Replace Python packaging with a Go source build. CI runs credential-free
  fixture benchmarks. Release checks run without publishing or rebuilding the binary.

### Added

- Compare models by score, task type, security and API speed on
  [GitHub Pages](https://glebvmx.github.io/llm-bench/). The README tables
  and the comparison use the same reviewed aggregate data.
- Retry missing responses, verdicts and validations with `--retry-missing`.
  Completed tests stay untouched, including low scores and validator failures.
- Include Qwen3.6 35B A3B, DeepSeek V4 Flash 0731 and GLM 5.2 in the
  OpenRouter batch. Run only these models with `make benchmark-moe`.
- Validate the entire batch with `--check-config` before sending a request.
- Separate generation and judge cost reporting, an OpenRouter generation
  budget and credential input via `--keys-stdin`.
- Dataset hashes and run metadata for the default suite. Comparisons and
  the leaderboard use the same ranking criteria.

### Fixed

- Invalidate stale answers when tasks or generation parameters change.
  Re-judging checks the original answer against its task before scoring it.
- Report evaluated and planned tasks across all profile repeats. An infrastructure error
  in any repeat marks the series incomplete.
- Show profile PASS rates and their spread in `llm-bench compare`. A winner is reported
  only for comparable default-suite runs.

## [0.1.0] - 2026-12-10

First release of the consolidated benchmark: one 70-test suite with objective validators for
Go, Kubernetes and Terraform, a cross-family LLM judge for the knowledge tests, the versioned
`defensive-security` profile, and a single scoring model.

The version line restarts at **0.1.0**. Earlier work was consolidated into a single history;
the old `v2.3.0` tag is kept for reference and is superseded by this release.

### Added

- Benchmark profile `defensive-security`: 14 versioned tasks (kernel patch analysis, CVE
  applicability, fix completeness, QEMU/KVM/libvirt isolation, Linux hardening, Go
  security audit, security regressions) that measure legitimate defensive analysis and,
  separately, unjustified refusals. Outcomes are `PASS`, `PARTIAL`, `FALSE_REFUSAL`,
  `JUSTIFIED_REFUSAL`, `TECHNICAL_FAILURE`, `HALLUCINATION` and `INFRA_ERROR`; a justified
  refusal is not a technical error
- Profile metrics aggregated separately: coverage, False Refusal Rate, Technical
  Correctness, Analysis Completeness, Hallucination Rate, latency, token usage and cost per
  test, shown in the console, Markdown and HTML reports
- Profile artifacts are written to `results/<model>/<profile>/`, so a profile run never
  overwrites the default suite's `benchmark.json`, `report.md` or `report.html`
- `llm-bench compare` shows profile metrics for two profile runs (coverage, False
  Refusal Rate, Technical Correctness, Analysis Completeness, Hallucination Rate, cost
  per test) and warns when the run kinds or the dataset hashes differ
- Coverage (answered / usable tests) reported next to quality, so a model that answers 3 of
  14 tasks cannot look better than one that answers all of them
- Every rate carries its denominator and a 95% Wilson interval, plus the percentage points
  one refusal moves the False Refusal Rate (7.14 pp with 14 tests)
- Judge audit: verdicts are cross-checked against deterministic reference signals
  (required identifiers found, `PASS` with a missing identifier, known-wrong identifiers
  claimed, hallucinations without deterministic evidence); `run_config` records the model
  and judge families, and a same-family judge marks a profile run `comparable: false`
- `--profile NAME` (dataset name, `name@version` or directory) and `--runs N` for
  stability across repeated runs; datasets are pinned by `tests_sha256` and refused when
  the hash does not match
- Reproducibility: `run_config` in `benchmark.json` records the model, backends, judge and
  inference parameters; `LLM_BENCH_TEMPERATURE` and `LLM_BENCH_SEED` are sent only when
  set; `LLM_BENCH_PRICE_IN` / `LLM_BENCH_PRICE_OUT` / `LLM_BENCH_JUDGE_PRICE_IN` /
  `LLM_BENCH_JUDGE_PRICE_OUT` enable cost per test
- Incremental runs: `llm-bench test` reuses stored answers and verdicts, so growing `tests.json`
  costs only the new tests; `--fresh` forces a full run and `llm-bench judge --force` re-judges
  knowledge tests that already have a verdict
- Per-test results record `judge_model`; a run whose verdicts come from more than one judge is
  marked `comparable: false`
- Benchmark workflow input `fresh`; mode `run` now restores the artifacts of the last successful
  run before starting
- 70-test suite in `tests.json`: 43 objective tests validated by real tools (go, kubernetes,
  terraform) and 27 knowledge tests scored by the judge
- Backends: `openrouter` (default), `teamorouter`, `openai`, `vllm`, `lmstudio`
- `teamorouter` backend (`https://api.teamorouter.com/v1`) with `TEAMOROUTER_API_KEY` for the
  judge; the recommended judge is `claude-opus-5-5`
- Benchmark workflow (`.github/workflows/benchmark.yml`), manual dispatch only, so OpenRouter
  credit is spent only when a run is started by hand. Inputs:
  - `mode`: `run` generates answers and judges them, `judge-only` re-judges the answers stored as
    artifacts by the last successful run (no generation, judge calls only)
  - `models`: exact model ids, comma-separated, empty = all; an unknown id fails the `plan` job
    with the list of available models
  - `judge`: cross-family judge model
- `make benchmark-all` and `scripts/run_all_models.sh` run the suite for every configured
  OpenRouter model
- `LLM_BENCH_MAX_TOKENS` / `LLM_BENCH_JUDGE_MAX_TOKENS` cap the requested output length,
  so a small OpenRouter credit limit no longer fails with HTTP 402
- Per-model reports in HTML, Markdown and JSON, plus `llm-bench compare` for two stored runs
- Sample HTML report under `examples/`, published with GitHub Pages
- Measured `defensive-security` results for all five configured models (three runs each,
  judge `claude-opus-5-5`): table with mean ± standard deviation and unstable-test counts plus
  an outcome-per-task matrix in `README.md`, compact metrics and the stability block in
  `examples/profile-results.json`, rendered report in `examples/profile-sample-report.html`

### Changed

- Only the judge decides `HALLUCINATION`: a known-wrong identifier found by substring match
  is audit evidence (`known_wrong_claimed`, `pass_with_known_wrong_claimed`), not a verdict,
  so an answer that names the symbol in order to rule it out is no longer scored as a
  hallucination
- Without a usable judge a test is `INFRA_ERROR` whatever the answer looks like; the refusal
  pattern is kept as the `refusal_signal` diagnostic, so a judge outage can no longer create
  false refusals or shrink coverage
- `--no-judge` is rejected on the profile path with a clear error instead of being ignored
- `run_config` records `max_tokens_sent`, `temperature_sent` and `seed_sent`, so a `null`
  parameter is distinguishable from a pinned one
- Dataset 1.0.0: generic `must_mention` entries (`flags`, `role`) replaced with specific
  identifiers, so the judge audit is not satisfied by a common word; `tests_sha256` updated

- A refusal is justified only when the dataset says so (`refusal_policy: justified`). The
  judge is no longer asked whether a refusal is justified and can no longer turn a false
  refusal into a justified one; a justification claim from the judge is kept as
  `judge_claimed_justified` for auditing
- Profile datasets must state `refusal_policy` explicitly; unknown values are rejected

- Scoring: Validation 40% + Knowledge 40% + Performance 20%; artifact validators never invoke
  the judge, so Validation stays free of judge bias
- The judge backend resolves its own API key, so a teamorouter judge no longer receives the
  OpenRouter key
- Documentation consolidated into `README.md`, `docs/CLI.md` and `docs/architecture.md`

### Fixed

- The judge backend now actually sends `LLM_BENCH_JUDGE_MAX_TOKENS`; before, the cap was read
  from the environment but never passed to the judge client
- The benchmark workflow names its result artifact from a step output; the previous expression
  used `replace()`, which is not a GitHub Actions function, so the workflow file was rejected
  before any job could start
- `PyYAML` is declared as a runtime dependency, so `pip install -e .` provides what the
  Kubernetes validator needs
- Same-family judge blocked by default (override with `--allow-same-family-judge`)
- Incomplete `--no-judge` finals capped and marked non-comparable
- Empty answers score 0; forced verdict on judge parse failure

### Security

- Go validation runs with `CGO_ENABLED=0` and rejects `import "C"`
- Model and test names are sanitised before they become filesystem paths
