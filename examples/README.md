# Measurement notes

[Interactive results](https://glebvmx.github.io/llm-bench/) · [Aggregate JSON](measurements/2026-12-29.json) · [Scoring rules](../docs/architecture.md#scoring)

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
It omits raw answers and billing records. Pages reads this file directly.
Use a full `benchmark.json` from your own run for [CLI comparisons](../docs/reports.md#compare-two-runs).

## Archive

The following reports retain their original versions and Claude Opus 5.5 verdicts.
The [earlier comparison](https://glebvmx.github.io/llm-bench/#earlier) pairs the
[original main scores](https://github.com/glebvmx/llm-bench/blob/9343cf346e210fbf5cca237e531489b51aa0a166/README.md#example-results)
with each model's `stability.pass_rate.mean` from the security data. The two
studies share Gemma 4 31B IT and cover all eight models in the full batch.

- [Gemma 4 26B A4B IT](https://glebvmx.github.io/llm-bench/sample-report.html) shows a local model's main report from v2.2.0.
- [Gemma 4 31B IT](https://glebvmx.github.io/llm-bench/profile-sample-report.html) shows three security repeats from v2.3.0.
- [Five-model security data](profile-results.json) covers three repeats per model. Evaluation counts and stability cover all repeats. Individual outcomes describe the first. The Qwen3-Coder series uses the [complete rerun](https://github.com/glebvmx/llm-bench/actions/runs/48584982354).

The [research index](../docs/research/README.md) links to the original tables
and the experiment on judge variability.
