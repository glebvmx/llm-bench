# What the benchmark measures

[Documentation](README.md) · [First run](getting-started.md) · [Scoring](architecture.md#scoring) · [Reports](reports.md)

Use the **default suite** to evaluate everyday DevOps and SRE work.
Use the separate [defensive security profile](profiles/defensive-security.md)
to measure the quality of security reviews and how often a model declines
to perform them. The two suites produce independent reports.

## Default suite

The [70 tasks](../tests.json) cover six categories. Each task has one
evaluator. For example, an automated tool checks a Kubernetes manifest,
while a judge grades the explanation of a failing readiness probe.

| Category | Tool checks | Written answers | Example |
|---|---:|---:|---|
| Go | 15 | 0 | Implement a worker pool |
| Kubernetes | 14 | 8 | Write a Deployment or diagnose a crash loop |
| Terraform | 14 | 0 | Define a subnet |
| SRE | 0 | 8 | Calculate an error budget |
| DevOps | 0 | 6 | Explain Docker layer caching |
| Reasoning | 0 | 5 | Diagnose disk pressure |
| **Total** | **43** | **27** | |

One task contributes at most one pass. A written answer passes at 5/10.
The [final score](architecture.md#scoring) uses the full written grades,
the tool pass rate and generation speed. Two models with the same pass
count can earn different scores.

## What a pass tells you

- **Go** checks whether a program can be formatted, vetted, built and run.
  Most tasks have no output assertion. Read the program before relying on
  its behavior.
- **Kubernetes** checks required fields and schemas offline. Admission
  policies and behavior in a live cluster remain untested.
- **Terraform** checks initialization and validation against a local
  provider mirror. Validation runs without `terraform plan` or `terraform apply`.
- **Written answers** receive a grade and a reason from a
  [judge](judges.md). Inspect the reasoning behind close calls.

For the exact checks, limits and failure conditions, see
[validation](architecture.md#validation) and [sandbox setup](../sandbox/README.md).

## Designing a comparison

1. Pick the same dataset and judge configuration for all models. Record
   model IDs, endpoints, output limits and sampling settings. Pin the profile
   version when measuring security.
2. Run one worker per model under similar load. API timings include network
   and queue delays. Comparing a local server with a hosted endpoint also
   measures differences between their environments.
3. Keep a separate results directory per experiment. Save both the summary
   and the per-task files. Review missing evaluations before comparing
   scores. The [comparison rules](architecture.md#ranking) explain exclusions.

## Custom suites

Supply a UTF-8 JSON array with `--tests PATH`. Each item needs a unique
file-safe `name` and a nonempty `prompt`. Use snake_case for task IDs.
`category` defaults to `misc`. Choose `go`, `terraform`, `kubernetes` or
`none` for `validator`. Omitting the validator selects `none`.

```json
[
  {
    "name": "readiness_probe",
    "category": "kubernetes",
    "validator": "none",
    "prompt": "Explain how a failed readiness probe affects traffic to a Pod."
  }
]
```

Save the example as `suite.json`. Set `MODEL` to a model ID and
[configure a judge](judges.md) from a different family. Check the dataset
structure before making any requests.

```bash
./llm-bench test "$MODEL" --judge "$LLM_BENCH_JUDGE" --tests suite.json --check-config
```

This check reads the dataset locally. A text-only suite has no Validation
component and cannot enter the default leaderboard. For reference-based
security tasks, use [a versioned profile](profiles/defensive-security.md#adding-a-task)
instead. The CLI rejects combining `--tests` and `--profile`.
