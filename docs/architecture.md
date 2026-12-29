# Architecture and scoring

[Documentation](README.md) · [Benchmark](benchmark.md) · [Reports](reports.md) · [Contributing](../CONTRIBUTING.md)

The [Go CLI](../internal/bench/cli.go) embeds both datasets. It coordinates
generation, evaluation and reporting on the host. Generated code runs in
disposable containers. Model and judge requests go to independently
configured endpoints.

## Pipeline

1. **Load.** The [dataset loader](../internal/bench/data.go) validates task
   names, prompts and validator types. It hashes the exact dataset bytes
   and checks a profile against its manifest.
2. **Prepare.** The [runner](../internal/bench/runner.go) locks the output
   directory, checks saved work and verifies the required tools and
   endpoints. A budgeted run also locks the shared results root.
3. **Generate.** The [client](../internal/bench/client.go) sends each prompt
   to the model. The runner saves the response before validation or judging.
   A budgeted request reserves its cost before dispatch and settles a paid
   response after saving it.
4. **Evaluate.** The task's validator selects either a tool or a judge.
   Workers can execute tasks concurrently. The summary retains dataset order.
5. **Publish locally.** The runner aggregates the task results and
   [writes the reports](../internal/bench/storage.go), replacing each file
   atomically. It writes `benchmark.json` last.

A generation fingerprint covers the task, model ID, backend, URL, output
limit, sampling settings and worker count. A verdict fingerprint also binds
the evaluation to the answer and judge settings. See [how to reuse saved
work](reports.md#resume-or-retry).

## Validation

The [extractor](../internal/bench/validators.go) looks for matching
triple-backtick code fences. Without fences, it treats the trimmed answer
as one block. With fences, it ignores unlabelled blocks and other languages.
A response over 2 MiB, more than 16 matching blocks or no usable block fails
validation.

Each matching block runs independently in an [offline sandbox](../sandbox/README.md).
All blocks must pass for the task to pass.

| Validator | Fence labels | Checks |
|---|---|---|
| Go | `go`, `golang` | Format, vet, build and run with cgo disabled. Execution has a 15-second limit. The quicksort fixture also checks the sorted sequence in stdout. |
| [Terraform](../internal/bench/validators_terraform.go) | `hcl`, `tf`, `terraform` | Initialize with the backend disabled and a local provider mirror, check formatting, then validate. A formatting warning alone allows a pass. |
| [Kubernetes](../internal/bench/validators_kubernetes.go) | `yaml`, `yml`, `kubernetes` | Check required fields and validate each document with strict kubeconform and pinned local schemas. |

A missing tool stops the run during preparation. Some transient Terraform
initialization errors return `N/A` and reduce validation coverage.

## Judge

For `validator` set to `none`, the [prompt builder](../internal/bench/judge_prompts.go)
combines the task, rubric and candidate answer. The default suite uses a
[normalized verdict](../internal/bench/judge.go) on a 0–10 scale. A missing
rationale caps the grade at 4 and a hallucination flag caps it at 3.
An unusable verdict with no score field leaves an evaluation gap.
See [choosing a judge](judges.md) for setup and limitations.

## Scoring

The [scorer](../internal/bench/scoring.go) rounds each component to two
decimal places before combining them.

| Component | Weight | Points out of 100 |
|---|---:|---|
| Validation | 40% | 100 × passed tool checks / completed tool checks. Only `PASS` and `FAIL` count as completed. |
| Knowledge | 40% | 10 × mean grade across written answers with a verdict. |
| Performance | 20% | 100 × mean positive tokens/s / reference tokens/s, capped at 100. The default reference is 75. |

When no positive throughput is available, Performance uses 100 × 15 seconds
divided by mean positive latency, capped at 100. When neither is available,
Performance contributes zero to a full score.

**Worked example.** A model passes 42 of 43 tool checks, averages 7/10 on
written answers and generates 60 tokens/s. Its components are 97.67, 70
and 80. The final score is **83.07** after rounding.

```text
0.40 × 97.67 + 0.40 × 70 + 0.20 × 80 = 83.068
```

Partial scores depend on which components are available.

- `no_judge` averages available Validation and Performance scores, capped at 80.
- `no_validation` averages Knowledge and Performance, capped at 85.
  Missing Performance contributes zero.
- `incomplete` has no scoreable component and no final score.

## Ranking

Check `comparable` and `notes` even when a report has a final score. The
runner excludes partial scoring modes, missing evaluations or provenance,
parallel generation, same-family judging, incompatible cached verdicts and
runs that changed the generation limit for missing answers. A judge giving
more than 40% of its grades as 10/10 also triggers an exclusion.

The [comparison code](../internal/bench/compare.go) requires full default
runs with complete validator coverage and matching task counts, dataset
SHA-256, judge ID, judge backend, judge configuration fingerprint and
performance reference. The judge fingerprint includes the endpoint, output
limit, sampling settings and rubric. It excludes credentials.

The terminal leaderboard scans sibling model directories and ranks eligible
runs by final score. Equal scores share a rank.

## Profiles

The [security rubric](profiles/defensive-security.md) uses reference points
and a refusal policy to classify answers. It reports quality, coverage,
refusals and stability separately. Profile comparisons have no overall winner.

## Reports

See [reading a report](reports.md) for result files, coverage, costs and
comparison examples. Follow the [security guidance](../SECURITY.md) when
handling generated content.
