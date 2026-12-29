# Reading a report

[Documentation](README.md) · [Scoring](architecture.md#scoring) · [Security metrics](profiles/defensive-security.md#metrics) · [Troubleshooting](troubleshooting.md)

After a run, open `report.html` locally to inspect the answers, validation
logs and judge verdicts. Use `report.md` for a text review and
`benchmark.json` for automated checks. The [examples](../examples/README.md)
include reports you can inspect without calling a model.

## Check completeness first

A successful command can still produce an incomplete evaluation. Check
these fields in `benchmark.json` before quoting a score.

| Question | Where to look |
|---|---|
| What ran? | `model`, `backend`, `benchmark_version`, `dataset` and `run_config` |
| Was every task evaluated? | Compare `tests` with `dataset.tests`. Check generation errors, missing verdicts and `validator_coverage`. For profiles, check `profile_metrics.evaluation` across all repeats. |
| Can I rank it? | Read `comparable`, `notes` and `scoring_mode`. Only eligible `full` runs can produce a winner. |
| Why did a task fail? | Find its entry in `tests`. Inspect `exit_code`, `warnings`, `validation_log` and `judge`. For profiles, read `outcome` and `validator_details`. |

For example, `42/43` automated checks passed means one recorded failure
if all 43 were evaluated. A score based on 42 passes and one unavailable
check can show **100% Validation** with partial coverage. The missing check
prevents ranking.

## Find the files

The default results root is `results` under your working directory.
`--results-dir` changes it. The CLI replaces slashes, backslashes and colons
in model IDs with underscores. For `z-ai/glm-5.2`, a run of each suite
produces this layout.

```text
results/
└── z-ai_glm-5.2/
    ├── benchmark.json
    ├── report.html
    ├── report.md
    ├── report.json
    ├── go_quicksort.json
    ├── go_quicksort.txt
    ├── go_quicksort.validate.log
    └── defensive-security/
        ├── benchmark.json
        ├── report.html
        ├── report.md
        ├── report.json
        └── attempt-…/
            └── repeat-01/
                ├── <task>.answer.json
                └── <task>.json
```

The tree shows selected files. `report.json` contains the same summary as
`benchmark.json` after a completed run. Each task gets a JSON record and a
text copy of its prompt and response. Validation output goes to
`<task>.validate.log` when available. Written tasks in the default suite
also get `<task>.judge.json` when a verdict exists.

For profiles, `profile_metrics.attempt_dir` identifies the saved attempt.
The top-level task files and `tests` show the first repeat. With multiple
repeats, `stability.json` includes each repeat's metrics and the series
summary. Use the attempt directory to inspect any individual response.

## Compare two runs

Point `compare` at two complete summaries. This command reads local files
and makes no model requests.

```bash
./llm-bench compare results/z-ai_glm-5.2/benchmark.json \
  results/google_gemma-4-31b-it/benchmark.json
```

The CLI shows measurements even when it cannot declare a winner.
A warning explains the first [eligibility check](architecture.md#ranking)
that failed. Profile comparisons show evaluated counts and PASS statistics
across repeats. Their other profile metrics describe the first repeat.

## Resume or retry

Keep the entire results tree. The summary alone cannot restore a run.

| Situation | Action |
|---|---|
| A run stopped before writing a summary | Repeat the original command with the same settings. The default suite reuses compatible answers and revalidates artifacts. A matching interrupted profile resumes its pending attempt. |
| A completed report has gaps | Append `--retry-missing` to the original `test` command. The CLI can validate a saved artifact or judge a saved answer without generating it again. |
| A completed task received a low score or failed validation | Keep the result. A negative verdict is a completed evaluation. |
| You want independent new answers | Start a separate experiment with `--results-dir` or use `--fresh`. Preserve the original directory before replacing any reports. |
| You want a different judge for the default suite | Save a copy of the experiment, then use [`judge`](CLI.md#judge) with `--force` to replace verdicts. |

Changing the token limit for missing generations via `--retry-max-tokens`
records `retry_max_tokens` on affected tasks and makes that run ineligible
for ranking. See [retry rules](CLI.md#retry-missing-evaluations).

## Costs

Read `run_config.generation_cost_usd` and `run_config.judge_cost_usd`
separately. Each has a corresponding `*_cost_kind` field.

- `reported` uses provider costs.
- `estimated` includes a calculation from token counts and configured
  prices per million tokens.
- `unavailable` means a total could not be calculated. A missing total
  does not imply a free request.

These totals cover the saved results across repeats. A retry can replace
a previous charge in the report, and a cached answer can carry a charge
from an earlier run. For budgeted generation, retain the results root's
`openrouter-spend.json`. Reconcile uncertain charges with provider usage
before resuming. See [credentials and costs](CLI.md#credentials-and-costs).

## Sharing results

Reports can contain prompts, answers, generated code and diagnostics.
Share reviewed aggregates and record dataset hashes, model IDs, the judge
configuration, repeat count, output limits and missing evaluations. Keep
raw reports and spend journals private. Follow the [security guidance](../SECURITY.md).
