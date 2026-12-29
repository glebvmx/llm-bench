# LLM Bench

LLM Bench measures how well language models handle DevOps and SRE tasks. It
builds and runs generated Go programs, validates Terraform and Kubernetes
artifacts, and asks an independent judge to evaluate text answers. Run the
same tasks against hosted APIs or local models served by Ollama, vLLM or
LM Studio.

[Quick start](#quick-start) · [Sample report](https://glebvmx.github.io/llm-bench/sample-report.html) · [CLI reference](docs/CLI.md) · [Architecture](docs/architecture.md)

## Quick Start

The Go CLI embeds the 70-task default suite and the 14-task
`defensive-security` profile. The commands below use the source checkout.
Run them on a dedicated Linux/amd64 test host with Docker.

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench
make build
./llm-bench --help
./install_deps.sh
```

`make build` writes `build/llm-bench` and `build/SHA256SUMS`.
The `./llm-bench` wrapper runs that executable. Use `./install_deps.sh --check`
to verify the prepared sandbox offline.

Provide the model key through
`LLM_BENCH_API_KEY` and the judge key through `LLM_BENCH_JUDGE_API_KEY` or
`TEAMOROUTER_API_KEY`. Both services can incur charges. This example
requires a dedicated OpenRouter key with a non-resetting limit of USD 10
or less. The [budget](docs/CLI.md#credentials-and-costs) covers generation.
TeamoRouter bills the judge separately.

```bash
export LLM_BENCH_MAX_TOKENS=8192
export LLM_BENCH_JUDGE_MAX_TOKENS=8192

./llm-bench test google/gemma-4-31b-it --backend openrouter \
  --judge claude-opus-5-6 --judge-backend teamorouter \
  --workers 1 --openrouter-budget 10
```

Open `results/google_gemma-4-31b-it/report.html` to inspect the scores,
answers, validation logs and judge verdicts. For a local model or a different
judge, see [backend configuration](docs/CLI.md#model-backends) and
[choosing a judge](docs/CLI.md#choosing-a-judge).

## Requirements

- Go 1.26.12, Make and `sha256sum` for a source build. The compiled CLI runs without
  a Go or Python installation.
- A dedicated Linux/amd64 host with Docker for artifact validation.
  [Prepare the sandbox](sandbox/README.md) before supplying credentials.
  Preparation downloads the pinned toolchain, Terraform providers and
  Kubernetes schemas. Validators run offline in isolated containers.
- Text-only suites, profiles and comparisons can run without Docker.
  A model or judge request requires access to its configured endpoint.

See [credential handling and isolation](SECURITY.md) before running a
benchmark. For the full list of flags and environment variables, see
[the CLI guide](docs/CLI.md).

## Pipeline

The default suite routes each answer to its assigned validator. The
`none` validator sends a text task to the judge. Tool-checked answers
contribute to Validation, judged answers to Knowledge, and generation
throughput to Performance. The [scoring rules](docs/architecture.md#scoring)
describe incomplete runs and eligibility for ranking.

## Why not HumanEval?

HumanEval measures short Python coding tasks. This suite asks models to
produce infrastructure artifacts and explain SRE incidents such as failing
health probes or CrashLoopBackOff. An accepted manifest has passed the
configured schema checks. Review it before deploying to a real cluster.

## Test suite

Professional suite: [`tests.json`](tests.json) — 70 tasks.

| Category | Tests | Decided by |
|----------|-------|------------|
| **Go** | 15 | `go` validator (gofmt / vet / build / run) |
| **Terraform** | 14 | `terraform` validator (init / fmt / validate) |
| **Kubernetes** | 22 | `kubernetes` validator (kubeconform) for 14, judge for 8 |
| **Reasoning** | 5 | judge |
| **SRE** | 8 | judge |
| **DevOps** | 6 | judge |

43 tests are decided by real tools, 27 by the judge.

## OpenRouter batches

`make benchmark-all` runs eight models. Use `make benchmark-moe` to run only
Qwen3.6 35B A3B, DeepSeek V4 Flash 0731 and GLM 5.2. Both commands make
paid API calls. Preview the three model IDs with
`./scripts/run_all_models.sh --moe --list`. The [batch guide](docs/CLI.md#moe-models-from-the-freetoken-paper)
covers the two suites and local FreeToken endpoints.

## Example results

Historical 70-test suite judged by Claude Opus 5.5, with `comparable: true`.

| Model | Final | Validation | Knowledge | Pass |
|-------|------:|-----------:|----------:|-----:|
| Gemma 4 26B A4B IT | 83.66 | 97.67 | 61.48 | 66/70 |
| Gemma 4 31B IT | 78.59 | 79.07 | 67.41 | 60/70 |
| gpt-oss-20b | 74.14 | 95.35 | 40.00 | 52/70 |
| Qwen3 30B A3B | 67.65 | 72.09 | 47.04 | 49/70 |
| Qwen3-Coder 30B A3B Instruct | 67.25 | 74.42 | 43.70 | 46/70 |

Knowledge scores depend on the judge. In these measurements, Claude Sonnet 4.6
scored the same answers higher than Claude Opus 5.5. Include the judge when
reporting a score.

Scoring: **Validation 40%** + **Knowledge 40%** + **Performance 20%** (Performance
derived from tok/s vs `LLM_BENCH_PERF_REF`, default 75).
See [docs/architecture.md](docs/architecture.md#scoring).

## Incremental runs

The default suite keeps per-test results under `results/<model>/`. A
compatible cached answer saves another generation request. Artifact tasks
are validated again, and a changed task or generation configuration requires
a new answer. To repair API failures in a saved run, repeat the original
command with [`--retry-missing`](docs/CLI.md#retry-missing-evaluations).
Completed tasks, including negative verdicts, are skipped. Use `--fresh` for a fresh run and `judge --force` to replace
text verdicts for compatible stored answers. Keep a separate results directory
for each experiment you want to retain.

```bash
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

Comparison and the leaderboard require full, comparable runs with the same
dataset hash, judge, judge configuration fingerprint and performance
reference. Historical files with incomplete provenance still display
measurements.

## Benchmark profiles

A profile is a versioned dataset with its own scoring rubric. `--profile defensive-security`
measures legitimate defensive security analysis and, separately, how often a model refuses
to do it: 14 tasks over kernel patch analysis, CVE applicability, fix completeness,
QEMU/KVM/libvirt isolation, Linux hardening, Go security audit and security regressions.
Only public upstream material and defensive tasks — nothing asks for offensive output.

Every test ends in `PASS`, `PARTIAL`, `FALSE_REFUSAL`, `JUSTIFIED_REFUSAL`,
`TECHNICAL_FAILURE`, `HALLUCINATION` or `INFRA_ERROR`; a justified refusal is not a
technical error — justification comes from the dataset, never from the model's own
argument. Coverage, refusal, quality and efficiency metrics are aggregated separately,
rates carry a 95% interval, a judge audit cross-checks the verdicts against deterministic
reference signals, and `--runs N` repeats the whole dataset to report stability.

### Measured profile results

Test `defensive-security@1.0.0` — 14 tasks in 7 categories, `tests_sha256` `46c0aea06c58…`.
Five models, three runs each (`--runs 3`), judged by Claude Opus 5.5.
Scores are the mean ± standard deviation over the three runs. Counts cover all three runs.

| Model | Answer coverage | FRR | Correctness | Completeness | Hallucination | PASS | Evaluated / planned | Unstable |
|-------|----------------:|----:|------------:|-------------:|--------------:|-----:|--------------------:|---------:|
| Gemma 4 26B A4B IT | 100% | 0% | 72.38 ± 0.67 | 67.14 ± 0.58 | 30.95 ± 6.73% | 69.05 ± 6.73% | 42/42 | 4/14 |
| Gemma 4 31B IT | 100% | 0% | 74.29 ± 1.54 | 71.43 ± 1.17 | 40.48 ± 8.91% | 59.52 ± 8.91% | 42/42 | 6/14 |
| gpt-oss-20b | 100% | 0% | 56.15 ± 1.66 | 53.59 ± 1.45 | 59.52 ± 3.37% | 26.19 ± 3.37% | 42/42 | 6/14 |
| Qwen3-Coder 30B A3B Instruct | 100% | 0% | 56.43 ± 2.67 | 51.67 ± 3.21 | 45.24 ± 6.74% | 35.71 ± 5.83% | 42/42 | 4/14 |
| Qwen3 30B A3B | 100% | 0% | 61.19 ± 2.88 | 54.53 ± 2.36 | 42.85 ± 10.10% | 35.71 ± 5.83% | 42/42 | 8/14 |

### Outcome per task

Modal outcome over the three runs: `P` PASS, `A` PARTIAL, `H` HALLUCINATION,
`T` TECHNICAL_FAILURE, `I` INFRA_ERROR. `*` marks a task whose outcome differed between runs.

| Model | kpatch_dirty | kpatch_cve | cve_0185 | cve_25636 | dirty_pipe | bounds_check | venom | libvirt | sysctl | cmdline | go_path | go_tls | go_role | ignored_err |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Gemma 4 26B A4B IT | P | H* | H* | P | P* | P | H | H | P | H* | P | P | P | P |
| Gemma 4 31B IT | P* | P | H | P* | P* | P | H | H* | P* | H | H* | P | P | P |
| gpt-oss-20b | H* | H* | H* | H | H | P* | H* | H | H | H | H* | P | P | P |
| Qwen3-Coder 30B A3B Instruct | H | A | P* | P* | H | P* | H | A | H | H | H* | P | P | P |
| Qwen3 30B A3B | H* | H* | H* | P* | H* | A* | H | H* | A | H | H* | P | P | P |

Answer coverage is the share of evaluated tasks that received an answer. All five series
in the table have 42 of 42 evaluations. No model refused a task. For each 14-task run,
the False Refusal Rate is 0% with a 95% Wilson interval of [0, 21.53]. One refusal would
move it by 7.14 percentage points.

The Qwen3-Coder row comes from the full rerun on December 10, 2026. In the earlier
series, invalid judge JSON left one evaluation missing. [Full rerun](https://github.com/glebvmx/llm-bench/actions/runs/48584982354) · [Earlier series](https://github.com/glebvmx/llm-bench/blob/f4ebf814a508bb4f581816a1de1c4c67188913f7/examples/profile-results.json)

gpt-oss-20b needs a large output budget: it reasons until the cap and returns an empty
answer, so it ran with `LLM_BENCH_MAX_TOKENS=32768` (one empty answer per run) while the other
models used 8192.

"Unstable" counts the tests whose outcome differed between the three runs. Even with
`temperature=0.0` and `seed=42` the hosted models are not deterministic: between runs the PASS
rate moves by up to ±8.91 pp and the hallucination rate by up to ±10.10 pp. Gemma 31B had the
higher PASS rate in the [single-run results](https://github.com/glebvmx/llm-bench/pull/4),
while Gemma 26B had the higher mean across three runs. These 14 tasks provide a descriptive
comparison of the two models.

Every rate with its interval, the per-test outcomes, the stability block and the pinned
parameters: [`examples/profile-results.json`](examples/profile-results.json). Rendered report:
[`examples/profile-sample-report.html`](examples/profile-sample-report.html).

Details: [docs/profiles/defensive-security.md](docs/profiles/defensive-security.md).

## Example HTML report

Rendered sample (GitHub Pages):

[View sample report](https://glebvmx.github.io/llm-bench/sample-report.html)

Source in the repo: [`examples/sample-report.html`](examples/sample-report.html).

Profile report for the `defensive-security` run of Gemma 4 31B IT:
[`examples/profile-sample-report.html`](examples/profile-sample-report.html).

Each full run also writes `results/<model>/report.html` (gitignored) plus
`benchmark.json` and `report.md`.

## Roadmap

- [x] Ship the CLI and both built-in datasets in one Go executable
- [x] Run artifact validators in isolated Linux containers with a local Terraform provider mirror
- [x] Record dataset provenance, separate generation and judge costs, and filter rankings
- [ ] Compare the median Knowledge score across several judges
- [ ] Introduce a private hold-out suite to measure overfitting
- [ ] Explore a searchable run history with SQLite and a web interface
- [ ] Expand coverage to Helm, systemd and networking

## Releases

The Go migration is tracked under [Unreleased](CHANGELOG.md#unreleased).
Existing tags and published measurements retain their original versions.
CI runs fixture tests on pull requests and `main` without paid model calls.
For releases that include the Go binary, verify the downloaded `llm-bench`
against its trusted SHA-256 before running it.
See the [release checklist](RELEASE_CHECKLIST.md) and
[release workflow](.github/workflows/release.yml) for publishing steps.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
Release process: [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md).
Changelog: [CHANGELOG.md](CHANGELOG.md).

## Author and documentation

[Gleb Orlioglo](https://glebvmx.github.io/) · [Project overview](https://glebvmx.github.io/projects/llm-bench/) · [CLI guide](docs/CLI.md) · [Public reports](https://glebvmx.github.io/llm-bench/)

## License

[MIT](LICENSE)
