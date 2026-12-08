# LLM Bench

Benchmark for evaluating **local LLMs** on real **DevOps / SRE** tasks.

Not toy coding puzzles — models must produce artifacts that pass real toolchains:
Terraform, Kubernetes, and Go — plus an independent LLM judge for
text reasoning.

## Features

- Real validators (not regex pretend-checks)
- `terraform validate`
- `kubeconform`
- `gofmt` / `go vet` / `go build`
- Independent LLM Judge (text tasks only)
- HTML reports
- Reproducible, comparable results

## Pipeline

```
Prompt
  ↓
Model
  ↓
Artifact extractor
  ↓
Validators
  ↓
Judge
  ↓
Scoring
  ↓
HTML Report
```

Objective tools decide whether Go / Terraform / Kubernetes artifacts
are correct. The judge is a **last resort** for text-only tasks (`validator: none`).

Details: [docs/architecture.md](docs/architecture.md).

## Why not HumanEval?

HumanEval and similar suites mostly score short Python functions against unit tests.
That is useful — and a different problem.

**LLM Bench** asks whether a model can:

- emit valid Kubernetes YAML that survives `kubeconform`
- write Terraform that `terraform validate` accepts
- write Go that formats, vets, and builds
- explain real SRE incidents (CrashLoopBackOff, probes, SLO/SLI/SLA)

Engineering assistants are judged on shippable infrastructure artifacts, not only
on puzzle-style code completion.

## Test suite

Professional suite: [`tests.json`](tests.json) (14 tasks).

| Category | Tests |
|----------|--------|
| **Go** | `go_quicksort`, `go_concurrency` |
| **Terraform** | `terraform_s3`, `terraform_vpc` |
| **Kubernetes** | `k8s_deployment_yaml`, `k8s_service`, plus explain / CrashLoop / readiness |
| **Reasoning** | `reasoning_debug` (ImagePullBackOff playbook) |
| **SRE** | `sre_slo` |
| **DevOps** | `devops_ci` |

Connectivity probes live in [`smoke_tests.json`](smoke_tests.json) and never affect Final score.

## Example results

Illustrative leaderboard from local runs (OpenRouter judge:
`anthropic/claude-sonnet-4.6`, `comparable: true`). Performance measurements
were taken on **NVIDIA Tesla V100-SXM2-32GB**. Your numbers will differ by
hardware and backend.

| Model | Final | Validation | Knowledge | tok/s |
|-------|------:|-----------:|----------:|------:|
| `gemma4:26b-a4b-it-q4_K_M` | 90.0 | 100.0 | 75.0 | 78.4 |
| `huihui_ai/gemma-4-abliterated:26b` | 89.33 | 100.0 | 73.33 | 78.0 |
| `gpt-oss:20b` | 88.67 | 100.0 | 71.67 | 92.7 |
| `qwen3-coder:30b` | 80.33 | 87.5 | 63.33 | 106.1 |
| `gemma4:31b` | 78.57 | 100.0 | 80.0 | 24.6 |
| `qwen3:30b` | 73.67 | 62.5 | 71.67 | 125.1 |
| `qwen2.5-coder:7b` | 68.67 | 75.0 | 46.67 | 87.0 |
| `qwen2.5-coder:14b` | 58.25 | 62.5 | 50.0 | 49.7 |

`tok/s` — average tokens per second over the suite (V100).

Scoring: **Validation 40%** + **Knowledge 40%** + **Performance 20%** (Performance
derived from tok/s vs `LLM_BENCH_PERF_REF`, default 75).
See [docs/architecture.md](docs/architecture.md#scoring) and
[docs/SCORING_AUDIT.md](docs/SCORING_AUDIT.md).

## Example HTML report

Rendered sample (GitHub Pages):

[View sample report](https://glebvmx.github.io/llm-bench/sample-report.html)

Source in the repo: [`examples/sample-report.html`](examples/sample-report.html).

Each full run also writes `results/<model>/report.html` (gitignored) plus
`benchmark.json` and `report.md`.

## Quick Start

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench

# Verify required toolchain
./install_deps.sh --check

# Offline smoke (validators + scoring, no live model)
make test
./llm-bench smoke

# Live connectivity only (does not update Final / compare scores)
./llm-bench test MODEL --smoke

# Full suite — recommended: OpenRouter DUT + strong cross-family judge on teamorouter
# (export both keys first; see SECURITY.md)
export LLM_BENCH_API_KEY=sk-or-...        # models under test
export TEAMOROUTER_API_KEY=sk-teamo-...  # judge
./llm-bench test google/gemma-4-26b-a4b-it \
  --backend openrouter \
  --judge claude-opus-5-5 \
  --judge-backend teamorouter

# Compare two runs
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

Makefile helpers:

```bash
make test
make lint
make benchmark MODEL=google/gemma-4-26b-a4b-it \
  JUDGE=claude-opus-5-5 JUDGE_BACKEND=teamorouter
make benchmark-all   # every OpenRouter model
make report
make clean
```

Optional install: `pip install -e .` (exposes `llm-bench` on `PATH`).

CLI reference: [docs/CLI.md](docs/CLI.md).

### Choosing a judge

Knowledge tasks (`validator: none`) are scored by an LLM judge. Prefer a
**strong, cross-family** judge — the reference setup uses teamorouter
(`claude-opus-5-5`), which is cheaper than the same model on OpenRouter.

| Mode | When to use |
|------|-------------|
| **TeamoRouter (recommended)** | Comparable runs and public scores. Separate `--judge-backend teamorouter` from the local DUT backend; needs `TEAMOROUTER_API_KEY`. |
| **OpenRouter** | Same shape, `--judge-backend openrouter` with vendor-prefixed ids such as `anthropic/claude-sonnet-4.6`. |
| **Local judge** | Air-gapped or cost-sensitive runs only. You need a **powerful** model (roughly 70B+ class, or another frontier local model you trust for rubrics) and must be confident it follows the judge prompt and returns calibrated scores. Small coding models are a poor judge. |
| **`--no-judge`** | Artifact / perf probing only. Final is capped and marked `comparable: false`. |

Same-family judges are blocked unless `--allow-same-family-judge` (not recommended
for leaderboards).

## Requirements

**Python** 3.11+

**Sandbox toolchain** (all required — missing tools abort the run):

| Tool | Role |
|------|------|
| **go** | `gofmt`, `go vet`, `go build` |
| **terraform** | `init -backend=false`, `fmt -check`, `validate` |
| **kubectl** | required sandbox binary |
| **kubeconform** | offline OpenAPI `-strict` for Kubernetes YAML |

Install / verify: `./install_deps.sh` or `./install_deps.sh --check`.

**Model backends**

| Backend | Default base URL |
|---------|------------------|
| `ollama` | `http://127.0.0.1:11434` |
| `openai` / `vllm` | `http://127.0.0.1:8000/v1` |
| `lmstudio` | `http://127.0.0.1:1234/v1` |
| `openrouter` | `https://openrouter.ai/api/v1` |

Common pattern: DUT on `ollama` / `vllm` / `lmstudio` / `openrouter`, judge on
`openrouter` via `--judge-backend` (or `LLM_BENCH_JUDGE_BACKEND`).

Common env vars: `OLLAMA_HOST`, `LLM_BENCH_BASE_URL`, `LLM_BENCH_API_KEY`,
`LLM_BENCH_TIMEOUT`, `LLM_BENCH_JUDGE`, `LLM_BENCH_JUDGE_BACKEND`,
`LLM_BENCH_JUDGE_BASE_URL`, `LLM_BENCH_JUDGE_API_KEY`,
`LLM_BENCH_PERF_REF` (default `75`), `TF_PLUGIN_CACHE_DIR`,
`LLM_BENCH_MAX_TOKENS`, `LLM_BENCH_JUDGE_MAX_TOKENS`.

`LLM_BENCH_MAX_TOKENS` / `LLM_BENCH_JUDGE_MAX_TOKENS` cap the requested output
length. Without them OpenRouter reserves the model default (65536 tokens for
`claude-sonnet-4.6`), which a small credit limit cannot cover and the request
fails with HTTP 402.

API key for OpenRouter: export `LLM_BENCH_API_KEY` in the shell that runs the
benchmark. Keep it out of the repository and out of committed files.

```bash
read -r -s -p 'OpenRouter key: ' LLM_BENCH_API_KEY && export LLM_BENCH_API_KEY
./llm-bench test google/gemma-4-26b-a4b-it \
  --backend openrouter \
  --judge anthropic/claude-sonnet-4.6 --judge-backend openrouter
```

See [SECURITY.md](SECURITY.md).

## Philosophy

Verification priority:

1. Real tool (`kubeconform`, `terraform validate`, `gofmt`)
2. Compiler / linter (`go build`, `go vet`, `gofmt`)
3. Local schema validator
4. Judge LLM — **only** for text tasks with no objective check

Code tasks never call the judge. Prefer a **cross-family** OpenRouter judge for
comparable Knowledge scores; a local judge is only appropriate if the model is
strong enough that you trust its rubrics. Same-family is blocked unless
`--allow-same-family-judge`. Runs with `comparable: false` should not be used
for leaderboards.

## Roadmap

- [ ] Multi-judge median for Knowledge
- [ ] Private hold-out suite for anti-overfit
- [ ] Offline Terraform provider mirror for fully air-gapped runs
- [ ] SQLite / web UI on top of `RunStore`
- [ ] Broader category coverage (Helm, systemd, networking)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
Release process: [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md).
Changelog: [CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)
