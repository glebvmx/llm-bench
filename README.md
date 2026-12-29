# LLM Bench

Test language models on 70 DevOps and SRE tasks and a separate set of 14
defensive security tasks. LLM Bench runs generated Go programs, checks
Kubernetes and Terraform files, and sends written answers to a judge.
Use a hosted API or serve a local model with Ollama, vLLM or LM Studio.

[Quick start](#quick-start) · [Run the three MoE models](#openrouter-batches) · [Scoring](docs/architecture.md#scoring) · [CLI guide](docs/CLI.md)

## Results · 29 December 2026

**GLM 5.2** passed 68 of 70 DevOps and SRE tasks and 12 of 14 security tasks.
**DeepSeek V4 Flash 0731** passed all 43 automated checks. Its only miss in
the main suite was a disk pressure diagnosis.

| Model | DevOps & SRE | Score / 100 | Security |
|:------|-------------:|------------:|---------:|
| GLM 5.2 | 68/70 | 86.33 | 12/14 |
| Gemma 4 31B IT | 66/70 | 84.55 | 11/14 |
| DeepSeek V4 Flash 0731 | 69/70 | 88.00† | 11/14† |
| Qwen3.6 35B A3B | 57/70 | 78.39† | 4/14 |

† **Excluded from ranking.** Seven tasks still had no answer after retries at 8,192 tokens.
We raised the limit to 32,768 for one main task each for DeepSeek and Qwen,
plus five security tasks for DeepSeek. All 336 evaluations are complete.

OpenRouter served the four models. Claude Opus 5.6 on TeamoRouter judged
the written answers and the [security profile](docs/profiles/defensive-security.md).
We ran each suite once per model and retried only missing results.
Security passes are separate from the main score.

<details>
<summary>Pass counts by task type and score calculation</summary>

| Model | Go | Kubernetes | Terraform | Written |
|:------|---:|-----------:|----------:|--------:|
| GLM 5.2 | 15/15 | 14/14 | 13/14 | 26/27 |
| Gemma 4 31B IT | 15/15 | 14/14 | 13/14 | 24/27 |
| DeepSeek V4 Flash 0731 | 15/15 | 14/14 | 14/14 | 26/27 |
| Qwen3.6 35B A3B | 15/15 | 14/14 | 11/14 | 17/27 |

The [70 tasks](tests.json) include 43 tool checks and 27 written answers.
A written answer passes at 5/10. The [score](docs/architecture.md#scoring)
uses the tool pass rate (40%), the mean written grade (40%) and generation
throughput (20%). All four models averaged over 75 tokens per second
through the API and earned the full 20 points for speed.

The security profile uses `defensive-security@1.0.0`. With one run per model,
one answer changes the pass rate by 7.14 percentage points.

We ran `google/gemma-4-31b-it` on CLI 0.1.1 and the
[three MoE models](docs/CLI.md#moe-models-from-the-freetoken-paper) on 0.1.2.
We rechecked Gemma's saved answers on 0.1.2 and filled gaps in the MoE runs
with `--retry-missing` on 0.1.4.

</details>

[Earlier results with Opus 5.5](https://github.com/glebvmx/llm-bench/blob/9343cf346e210fbf5cca237e531489b51aa0a166/README.md#example-results)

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

./llm-bench test z-ai/glm-5.2 --backend openrouter \
  --judge claude-opus-5-6 --judge-backend teamorouter \
  --workers 1 --openrouter-budget 10
```

Open `results/z-ai_glm-5.2/report.html` to inspect the scores,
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

## OpenRouter batches

Preview the three MoE model IDs without credentials or API calls.

```bash
./scripts/run_all_models.sh --moe --list
```

With [both providers configured](docs/CLI.md#credentials-and-costs), run
GLM 5.2, DeepSeek V4 Flash 0731 and Qwen3.6 35B A3B. The first command
runs the main suite. The second runs the security profile. Both incur charges.

```bash
make benchmark-moe
LLM_BENCH_PROFILE=defensive-security@1.0.0 LLM_BENCH_RUNS=1 make benchmark-moe
```

Use `make benchmark-all` for all eight configured models. The
[batch guide](docs/CLI.md#batch-runs) covers the generation budget, model IDs
and local FreeToken endpoints.

## Incremental runs

The default suite keeps per-test results under `results/<model>/`. A
compatible cached answer saves another generation request. Artifact tasks
are validated again, and a changed task or generation configuration requires
a new answer. To repair API failures in a saved run, repeat the original
command with [`--retry-missing`](docs/CLI.md#retry-missing-evaluations).
Completed tasks, including negative verdicts, are skipped. Use `--fresh` to
start over and `judge --force` to replace text verdicts for compatible stored
answers. Keep a separate results directory for each experiment you want to retain.

```bash
./llm-bench compare results/model_a/benchmark.json results/model_b/benchmark.json
```

Comparison and the leaderboard require full, comparable runs with the same
dataset hash, judge, judge configuration fingerprint and performance
reference. Historical files with incomplete provenance still display
measurements.

## Benchmark profiles

Use `--profile defensive-security@1.0.0` to check how a model interprets
kernel patches, assesses the impact of a CVE or reviews hardening settings.
The [profile guide](docs/profiles/defensive-security.md) explains the
rubric, including how it distinguishes hallucinations, justified refusals
and infrastructure failures. Use [`--runs N`](docs/CLI.md#profiles) to measure
stability across repeated evaluations.

## Example HTML reports

Every run writes `report.html`, `report.md` and `benchmark.json` in its results
directory. The [archived examples](examples/README.md) include a
[main report](https://glebvmx.github.io/llm-bench/sample-report.html) and
[a security report](https://glebvmx.github.io/llm-bench/profile-sample-report.html)
from earlier runs with Claude Opus 5.5.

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
