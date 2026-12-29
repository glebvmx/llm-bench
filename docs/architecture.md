# Architecture

The Go executable contains the default suite and the versioned
`defensive-security` profile. The [command parser](../internal/bench/cli.go)
configures the model and judge independently. It calls the same evaluation
pipeline from a checkout or an installed binary. See the [CLI](CLI.md)
for the invocation and credentials.

## Pipeline

1. [Load the dataset](../internal/bench/data.go), reject duplicate task IDs
   and invalid validators, and calculate a SHA-256 digest. A profile must
   match its manifest and include reference points and a refusal policy.
2. Resolve compatible stored answers for the default suite. Check any
   required [validator tools](../internal/bench/validators_sandbox.go)
   before spending on generation.
3. Request answers from the configured OpenAI-compatible endpoint. The model
   and judge can use distinct base URLs, credentials and token limits.
4. For artifact tasks, extract matching code blocks and run the assigned
   validator. For text tasks, send the answer and rubric to the judge.
5. Write per-task artifacts, compute scores and record the dataset,
   judge and inference settings with the run. See [incremental runs](../README.md#incremental-runs).

## Validation

[Extraction](../internal/bench/validators.go) selects language-matched
fences. An answer without fences is considered a single block. Fences
in other languages are ignored.

| Validator | Checks |
|---|---|
| Go | Format, vet, build and run the executable with cgo disabled. The quicksort task also checks output |
| [Terraform](../internal/bench/validators_terraform.go) | Initialize with backend disabled against a local provider mirror, check formatting and validate |
| [Kubernetes](../internal/bench/validators_kubernetes.go) | Check YAML documents and run kubeconform in strict mode with local schemas |

Each block runs inside a disposable container under resource limits.
[Sandbox preparation](../sandbox/README.md) downloads dependencies in
advance. A missing sandbox or tool stops the run. A rejected artifact
counts as a failed validation.

## Judge

The [prompt builder](../internal/bench/judge_prompts.go) separates the
rubric from the candidate answer. The [judge parser](../internal/bench/judge.go)
reads the structured verdict, including the score, rationale and
hallucination flag. Only tasks with `validator: none` contribute to Knowledge.
Use a [cross-family judge](CLI.md#choosing-a-judge) across an experiment.

## Scoring

The [scoring implementation](../internal/bench/scoring.go) uses a
100-point scale for each component.

| Component | Weight | Computation |
|---|---:|---|
| Validation | 40% | 100 × PASS / (PASS + FAIL) across artifact tasks. Coverage reports unavailable checks separately |
| Knowledge | 40% | Mean text verdict on a 0–10 scale multiplied by 10. A score of at least 5 passes a task |
| Performance | 20% | 100 × mean positive throughput / reference throughput, capped at 100. The reference defaults to 75 tokens/s |

When throughput is unavailable, Performance uses 100 × 15 seconds divided
by mean positive latency, capped at 100. In full mode the final score is
`0.4 × Validation + 0.4 × Knowledge + 0.2 × Performance`.

Without Knowledge, the score averages the available Validation and
Performance components and caps the result at 80. With Knowledge but
no Validation, the cap is 85 and Knowledge and Performance each carry
half the weight. Runs with no scoreable component have no final score.

The [comparison policy](../internal/bench/compare.go) applies to both
`compare` and the terminal leaderboard. A final score alone does not
establish eligibility. Ranking requires comparable full runs, matching
provenance, a consistent reference throughput and complete validation.
The judge fingerprint covers the endpoint, model, backend, generation
limits, temperature, seed and rubric for the dataset. Credentials never
enter the fingerprint.

## Profiles

[Defensive security](profiles/defensive-security.md) assigns one
[outcome](../internal/bench/profile.go) per answer against versioned
reference material. Infrastructure failures reduce evaluation coverage.
The profile reports refusal rate, technical correctness, completeness,
hallucination rate and efficiency separately. It has no final score.

Each repeat generates a new set of responses. [Profile metrics](../internal/bench/profile_metrics.go)
track outcome counts, Wilson intervals and judge audit signals.
For multiple repeats, `stability.json` includes distributions by task,
variation across runs and series-wide evaluation counts.

## Reports

The CLI stores `benchmark.json` and the detailed [Markdown](../internal/bench/report.go)
and [HTML](../internal/bench/report_html.go) reports under `results/<model>/`.
A profile uses a separate child directory. HTML reports work offline
and escape the model and judge text. Markdown uses fences longer than
the longest sequence of backticks in each code block. Review
[security guidance](../SECURITY.md) before sharing results.
