# Measurement notes

[Interactive results](https://glebvmx.github.io/llm-bench/) · [Aggregate JSON](measurements/2026-12-30.json) · [Scoring rules](../docs/architecture.md#scoring)

## 30 December 2026

We ran the [full batch](../docs/models.md#batch-selection) from scratch.
Each model completed 70 main tasks and 14 defensive security tasks once,
for 672 evaluations. The [snapshot](measurements/2026-12-30.json) contains
aggregate measurements and dataset hashes. Raw answers and billing records
stay private.

### Run settings

We used [CLI 0.1.4](https://github.com/glebvmx/llm-bench/commit/5c4078af16bd19bca155b81a875d0211f1397f29)
with one worker, one model at a time and a 600-second request timeout.
OpenRouter served all eight models with the same 32,768-token output
limit. We left the seed and temperature at provider defaults.
The Go, Kubernetes and Terraform validators checked 43 answers per model.
Claude Opus 5.6 via TeamoRouter graded the remaining 27 main answers and
all 14 security answers with an output limit of 8,192 tokens per judgment.

### Retries

Three main tasks needed a second judgment on the saved answer. Those
were `reasoning_disk_pressure` for Gemma 4 26B, `k8s_rolling_update` for
Gemma 4 31B and `k8s_crashloop` for Qwen3-Coder. DeepSeek reached the
output limit without returning an answer on one security task,
`dirty_pipe_partial_backport`. It answered on retry at the same limit.
We kept all completed results, including failed checks and low grades.

### Reading the results

The [main score](../docs/architecture.md#scoring) uses the mean written
grade. The pass count uses a threshold of 5/10 for each written answer.
Security has its own rubric. One pass changes the security pass rate by
7.14 percentage points. With one run per model, small differences may
reflect variation in answers, judgments or API performance.

Speed averages positive generation rates across the main suite. A mean
of 75 tokens per second earns all 20 speed points. Latency includes network
and provider queue time.

## 29 December 2026

Each of four models completed the [70 main tasks](../tests.json) and one
[14-task security profile](../docs/profiles/defensive-security.md). The final
reports contain 336 evaluations. Each observation comes from a single run.
One answer changes the security pass rate by 7.14 percentage points.

OpenRouter served the models. Claude Opus 5.6 graded the written answers and
the security profile. Go, Kubernetes and Terraform validators checked the
other 43 answers per model. Only the main suite has a weighted score.

| Model ID | Initial CLI | Main tasks with a higher limit | Security tasks with a higher limit |
|---|---|---:|---:|
| `z-ai/glm-5.2` | 0.1.2 | 0 | 0 |
| `google/gemma-4-31b-it` | 0.1.1 | 0 | 0 |
| `deepseek/deepseek-v4-flash-0731` | 0.1.2 | 1 | 5 |
| `qwen/qwen3.6-35b-a3b` | 0.1.2 | 1 | 0 |

### What changed on retry

We rechecked Gemma's saved main answers with 0.1.2. For the three other
models, 240 of 252 results stayed unchanged. CLI 0.1.4 filled the gaps with
11 new answers and one new verdict on a saved answer. Those counts cover
distinct tasks. Some requests took several attempts.

Seven tasks still lacked an answer after retries at 8,192 tokens. We allowed
32,768 tokens for those tasks alone. The dagger marks affected series.
They remain visible so readers can inspect the measurements. The CLI
excludes mixed-limit runs from rankings. The security profile always
reports individual outcomes without declaring a winner.

### How to read timing

We used one worker per model. The three MoE series ran concurrently.
Gemma ran separately. The speed column averages positive tokens-per-second
measurements from the main suite. Latency covers generation requests and
includes network and queue time. The measurements describe the hosted API.
Local inference on the same model can have very different performance.

### Using the data

The [snapshot](measurements/2026-12-29.json) contains model IDs, suite hashes,
pass counts, score components, timing, security outcomes and comparability.
It omits raw answers and billing records.
Use a full `benchmark.json` from your own run for [CLI comparisons](../docs/reports.md#compare-two-runs).

## Archive

The following reports retain their original versions and Claude Opus 5.5 verdicts.
The [earlier comparison](https://glebvmx.github.io/llm-bench/#earlier) pairs the
[original main scores](https://github.com/glebvmx/llm-bench/blob/9343cf346e210fbf5cca237e531489b51aa0a166/README.md#example-results)
with each model's `stability.pass_rate.mean` from the security data.

- [Gemma 4 26B A4B IT](https://glebvmx.github.io/llm-bench/sample-report.html) shows a local model's main report from v2.2.0.
- [Gemma 4 31B IT](https://glebvmx.github.io/llm-bench/profile-sample-report.html) shows three security repeats from v2.3.0.
- [Five-model security data](profile-results.json) covers three repeats per model. Evaluation counts and stability cover all repeats. Individual outcomes describe the first. The Qwen3-Coder series uses the [complete rerun](https://github.com/glebvmx/llm-bench/actions/runs/48584982354).

The [research index](../docs/research/README.md) links to the original tables
and the experiment on judge variability.
