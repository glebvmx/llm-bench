# LLM Bench

[![CI](https://github.com/glebvmx/llm-bench/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/glebvmx/llm-bench/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/glebvmx/llm-bench?label=release)](https://github.com/glebvmx/llm-bench/releases/latest)
[![MIT license](https://img.shields.io/badge/license-MIT-31755e)](LICENSE)

Compare language models on real DevOps and SRE work. LLM Bench runs Go programs,
checks Kubernetes manifests and Terraform configurations, and asks an independent
judge to grade written answers. A separate profile tests defensive security analysis.

[**Explore results ↗**](https://glebvmx.github.io/llm-bench/) · [Quick start](#quick-start) · [Methodology](docs/benchmark.md) · [Documentation](docs/README.md)

## Results

**30 December 2026** · 8 models · 672 evaluations · Claude Opus 5.6 as judge

DeepSeek V4 Flash 0731 scored highest in the [full batch](docs/models.md#batch-selection).
It passed all 43 automated checks, 26 of 27 written tasks and 13 of 14
security tasks. GLM 5.2 and Gemma 4 31B IT also passed all 43 automated checks.

| Model | Score | Main | Security |
|:------|------:|-----:|---------:|
| DeepSeek V4 Flash 0731 | 88.74 | 69/70 | 13/14 |
| GLM 5.2 | 88.15 | 68/70 | 10/14 |
| Gemma 4 31B IT | 85.18 | 66/70 | 10/14 |
| Gemma 4 26B A4B IT | 85.14 | 66/70 | 9/14 |
| Qwen3.6 35B A3B | 78.98 | 58/70 | 4/14 |
| gpt-oss-20b | 69.57 | 44/70 | 5/14 |
| Qwen3 30B A3B | 67.76 | 49/70 | 6/14 |
| Qwen3-Coder 30B A3B Instruct | 62.24 | 46/70 | 4/14 |

All eight models used the same 32,768-token output limit, including retries.
The score covers the 70 DevOps and SRE tasks on a 100-point scale.
Security passes count separately.

<details>
<summary>Pass counts by task type and scoring method</summary>

| Model | Go | K8s | TF | Text |
|:------|---:|----:|---:|-----:|
| DeepSeek V4 Flash 0731 | 15 | 14 | 14 | 26 |
| GLM 5.2 | 15 | 14 | 14 | 25 |
| Gemma 4 31B IT | 15 | 14 | 14 | 23 |
| Gemma 4 26B A4B IT | 15 | 14 | 13 | 24 |
| Qwen3.6 35B A3B | 15 | 14 | 11 | 18 |
| gpt-oss-20b | 14 | 14 | 10 | 6 |
| Qwen3 30B A3B | 14 | 10 | 6 | 19 |
| Qwen3-Coder 30B A3B Instruct | 14 | 13 | 9 | 10 |
| **Tasks** | **15** | **14** | **14** | **27** |

Tools check Go programs, Kubernetes manifests (K8s) and Terraform
configurations (TF). The judge grades written answers. A grade of 5/10 passes.
The [main score](docs/architecture.md#scoring) combines validation (40%),
mean written grade (40%) and speed (20%). An average of 75 tokens/s earns
all 20 speed points. The [security profile](docs/profiles/defensive-security.md)
has its own rubric and contributes no points to the main score.

We ran both suites once per model through OpenRouter. The [measurement notes](examples/README.md#30-december-2026)
cover run settings, retries and the limits of a single observation.

</details>

[Interactive comparison](https://glebvmx.github.io/llm-bench/) · [Aggregate JSON](examples/measurements/2026-12-30.json) · [Earlier studies](docs/research/README.md)

### Earlier results

The [29 December snapshot](examples/measurements/2026-12-29.json) covers four
models with Claude Opus 5.6 as judge. The [notes](examples/README.md#29-december-2026)
show how many tasks needed a higher token limit on retry.

**Claude Opus 5.5** · 5 models · 70 main tasks and three runs of 14 security tasks per model

| Model | Score | Main | Security pass rate |
|:------|------:|-----:|-------------------:|
| Gemma 4 26B A4B IT | 83.66 | 66/70 | 69.05% |
| Gemma 4 31B IT | 78.59 | 60/70 | 59.52% |
| gpt-oss-20b | 74.14 | 52/70 | 26.19% |
| Qwen3 30B A3B | 67.65 | 49/70 | 35.71% |
| Qwen3-Coder 30B A3B Instruct | 67.25 | 46/70 | 35.71% |

The [original table](https://github.com/glebvmx/llm-bench/blob/9343cf346e210fbf5cca237e531489b51aa0a166/README.md#example-results)
reports the main score and passes. The [security archive](examples/profile-results.json)
reports the mean pass rate across three runs. Keep the two judges' scores separate.

## Quick start

### Requirements

Use the current `main` checkout for the Go CLI. The release badge tracks the
latest published tag. For a source build, use Go 1.26.12, Make and GNU coreutils.
The default suite also requires a dedicated Linux/amd64 host with Docker.

```bash
git clone https://github.com/glebvmx/llm-bench.git
cd llm-bench
make build
./llm-bench test z-ai/glm-5.2 --no-judge --check-config
```

This checks the arguments and dataset offline. To run the benchmark,
[prepare the sandbox](sandbox/README.md), then [configure the model and judge](docs/getting-started.md).
Both services can incur charges. The example requires a [capped key](docs/CLI.md#credentials-and-costs)
and a separate judge set with `LLM_BENCH_JUDGE` and `LLM_BENCH_JUDGE_BACKEND`.

```bash
export LLM_BENCH_MAX_TOKENS=8192 LLM_BENCH_JUDGE_MAX_TOKENS=8192
./llm-bench test z-ai/glm-5.2 --backend openrouter --openrouter-budget 10
./llm-bench test z-ai/glm-5.2 --backend openrouter --openrouter-budget 10 \
  --profile defensive-security@1.0.0
```

Open `results/z-ai_glm-5.2/report.html` for the main suite. The security
report lives in the `defensive-security/` subdirectory.

### Local and hosted models

Use [Ollama, vLLM, LM Studio or another compatible server](docs/models.md).
To preview the [three-model batch](docs/CLI.md#moe-models-from-the-freetoken-paper)
without credentials, run `./scripts/run_all_models.sh --moe --list`.

### Incremental runs

Append [`--retry-missing`](docs/CLI.md#retry-missing-evaluations) to the original
command to fill gaps. A missing judgment reuses the saved answer. Completed
tasks stay untouched, including failed checks and low grades.

## Documentation

[Start here](docs/README.md) · [CLI reference](docs/CLI.md) · [Choose a judge](docs/judges.md) · [Read reports](docs/reports.md) · [Troubleshooting](docs/troubleshooting.md)

[Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Changelog](CHANGELOG.md) · [Releases](RELEASE_CHECKLIST.md)

[Gleb Orlioglo](https://glebvmx.github.io/) · [Project overview](https://glebvmx.github.io/projects/llm-bench/) · [MIT license](LICENSE)
