# Migration reference

[python.json](python.json) records the behavior of the original implementation
at [commit 7d697d8](https://github.com/glebvmx/llm-bench/commit/7d697d816fa4122c1dddd1bcd99ab0f27e038232).
The Go tests read the fixture directly. No Python environment is required.

## What the tests verify

- [Dataset inventory](../data_test.go) checks the source commit, the count
  of 188 recorded test names and the SHA-256 hashes of the main suite and
  security profile 1.0.0. The name inventory does not record test execution.
- [Scoring parity](../scoring_parity_test.go) checks 128 combinations of
  missing, zero, intermediate and perfect scores with and without judging.
  It distinguishes a missing value from zero.
- The same test checks 18 verdicts covering numeric strings, clamping,
  the pass threshold and hallucination penalties. Four profile aggregates
  cover all outcomes, complete success, infrastructure failure and a mixed run.

From the repository root, use the [development toolchain](../../../CONTRIBUTING.md#development-setup)
to run these checks without model credentials or Docker.

```bash
go test ./internal/bench -run '^TestPython(DatasetInventory|ScoringParity)$'
```

## Reviewing a difference

Keep the original fixture intact. Trace an unexpected value back to
`final_score`, `normalize_verdict` or `defensive_security.aggregate` at
the recorded commit. The profile inputs use sequential task IDs starting
at `t0`, 1.5 seconds per task, correctness 8 and completeness 7. Exclude
machine-dependent timing from equality checks.

The Go runner also isolates artifact execution, checks provenance before
reusing results or ranking runs, and keeps generation credentials separate
from a judge on a different endpoint. Check these behaviors against the
[current design](../../../docs/architecture.md).
