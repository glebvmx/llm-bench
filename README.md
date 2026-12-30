# LLM Bench

[![CI](https://github.com/glebvmx/llm-bench/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/glebvmx/llm-bench/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/glebvmx/llm-bench?label=release)](https://github.com/glebvmx/llm-bench/releases/latest)
[![MIT license](https://img.shields.io/badge/license-MIT-31755e)](LICENSE)

Compare language models on real DevOps and SRE work. LLM Bench runs Go programs,
checks Kubernetes manifests and Terraform configurations, and asks an independent
judge to grade written answers. A separate profile tests defensive security analysis.

[**Explore results ↗**](https://glebvmx.github.io/llm-bench/) · [Quick start](#quick-start) · [Methodology](docs/benchmark.md) · [Documentation](docs/README.md)

## Results

The [full batch](docs/models.md#batch-selection) covers eight models. Four appear
below and five in the [earlier comparison](#earlier-results). Gemma 4 31B IT
appears in both. Each comparison uses a different judge.

**29 December 2026** · 4 models · 336 evaluations · Claude Opus 5.6 as judge

| Model | Score | Main | Security |
|:------|------:|-----:|---------:|
| GLM 5.2 | 86.33 | 68/70 | 12/14 |
| Gemma 4 31B IT | 84.55 | 66/70 | 11/14 |
| DeepSeek V4 Flash 0731 | 88.00† | 69/70 | 11/14† |
| Qwen3.6 35B A3B | 78.39† | 57/70 | 4/14 |

† **Outside the ranking.** Seven tasks still had no answer after retries at
8,192 tokens. We raised the limit to 32,768 for one main task each for DeepSeek
and Qwen, plus five security tasks for DeepSeek.

The score covers the 70 DevOps and SRE tasks on a 100-point scale.
Security passes count separately. DeepSeek passed all 43 automated checks.
Its only miss in the main suite was a disk pressure diagnosis.

<details>
<summary>Pass counts by task type and scoring method</summary>

| Model | Go | K8s | TF | Text |
|:------|---:|-----------:|----------:|--------:|
| GLM 5.2 | 15 | 14 | 13 | 26 |
| Gemma 4 31B IT | 15 | 14 | 13 | 24 |
| DeepSeek V4 Flash 0731 | 15 | 14 | 14 | 26 |
| Qwen3.6 35B A3B | 15 | 14 | 11 | 17 |
| **Tasks** | **15** | **14** | **14** | **27** |

Tools check Go programs, Kubernetes manifests (K8s) and Terraform
configurations (TF). A judge grades the text answers.
The [main score](docs/architecture.md#scoring) combines validation (40%),
mean written grade (40%) and speed (20%). A written answer passes at 5/10.
All four models averaged over 75 tokens/s through the API, earning the full
20 speed points. The [security profile](docs/profiles/defensive-security.md)
has its own rubric and contributes no points to the main score.

We ran each suite once per model through OpenRouter. The [measurement notes](examples/README.md)
cover the CLI versions, retries and limits of a single observation.

</details>

[Interactive comparison](https://glebvmx.github.io/llm-bench/) · [Aggregate JSON](examples/measurements/2026-12-29.json) · [Earlier studies](docs/research/README.md)

### Earlier results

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
